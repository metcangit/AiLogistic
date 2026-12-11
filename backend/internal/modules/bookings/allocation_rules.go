package bookings

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgconn"

	"logistics/internal/shared/basemodel"
	"logistics/internal/shared/codes"
	"logistics/internal/shared/money"
)

const (
	strategyManual      = "MANUAL"
	strategyFirstAccept = "FIRST_ACCEPT"
	strategyLowestRate  = "LOWEST_RATE"

	seedManualRule = "BAR-000001"
	seedFirstRule  = "BAR-000002"
	seedLowestRule = "BAR-000003"
)

type AllocationRule struct {
	basemodel.Model
	AllocationRuleInput
}

type AllocationRuleInput struct {
	Name                     *string     `json:"name"`
	Strategy                 *string     `json:"strategy"`
	MinAcceptedBids          *int        `json:"minAcceptedBids"`
	RateCeilingPercent       *money.Rate `json:"rateCeilingPercent"`
	RequireRemarksOnOverride *bool       `json:"requireRemarksOnOverride"`
	FallbackToNextRanked     *bool       `json:"fallbackToNextRanked"`
	VehicleTypeCode          *string     `json:"vehicleTypeCode"`
	OriginBranchCode         *string     `json:"originBranchCode"`
	DestinationBranchCode    *string     `json:"destinationBranchCode"`
	CustomerCode             *string     `json:"customerCode"`
	Priority                 *int        `json:"priority"`
	IsDefault                *bool       `json:"isDefault"`
	IsActive                 *bool       `json:"isActive"`
}

func (in AllocationRuleInput) scoped() bool {
	return in.VehicleTypeCode != nil || in.OriginBranchCode != nil || in.DestinationBranchCode != nil || in.CustomerCode != nil
}

func approvalForStrategy(strategy string) string {
	switch strategy {
	case strategyFirstAccept:
		return ApprovalAutoFirstAccept
	case strategyLowestRate:
		return ApprovalAutoLowestRate
	default:
		return ApprovalManual
	}
}

func (s *Service) ListAllocationRules(ctx context.Context) ([]AllocationRule, error) {
	return s.repo.listAllocationRules(ctx)
}

func (s *Service) GetAllocationRule(ctx context.Context, code string) (AllocationRule, error) {
	if !codes.Validate(codes.BAR, code) {
		return AllocationRule{}, errNotFound
	}
	rule, err := s.repo.allocationRule(ctx, code)
	if isNoRows(err) {
		return AllocationRule{}, errNotFound
	}
	return rule, err
}

func validateAllocationRule(in AllocationRuleInput) (AllocationRuleInput, error) {
	fields := map[string]any{}
	name := strings.TrimSpace(deref(in.Name))
	if name == "" || utf8.RuneCountInString(name) > 100 || strings.ContainsRune(name, 0) {
		fields["name"] = "enter a name of 1 to 100 characters"
	}
	in.Name = &name
	switch deref(in.Strategy) {
	case strategyManual, strategyFirstAccept, strategyLowestRate:
	default:
		fields["strategy"] = "choose MANUAL, FIRST_ACCEPT or LOWEST_RATE"
	}
	if in.MinAcceptedBids != nil && *in.MinAcceptedBids < 1 {
		fields["minAcceptedBids"] = "must be a positive integer"
	}
	if in.Priority != nil && *in.Priority < 1 {
		fields["priority"] = "must be a positive integer"
	}
	if in.RateCeilingPercent != nil && (!in.RateCeilingPercent.Positive() ||
		in.RateCeilingPercent.GreaterThan(money.MustRate("99999.99").Decimal)) {
		fields["rateCeilingPercent"] = "must be above zero and at most 99999.99"
	}
	for _, scope := range []struct {
		prefix, field string
		code          *string
	}{
		{codes.VTY, "vehicleTypeCode", in.VehicleTypeCode},
		{codes.BRN, "originBranchCode", in.OriginBranchCode},
		{codes.BRN, "destinationBranchCode", in.DestinationBranchCode},
		{codes.USR, "customerCode", in.CustomerCode},
	} {
		if scope.code != nil && !codes.Validate(scope.prefix, *scope.code) {
			fields[scope.field] = "enter a valid code or omit the scope"
		}
	}
	if in.OriginBranchCode != nil && deref(in.OriginBranchCode) == deref(in.DestinationBranchCode) {
		fields["destinationBranchCode"] = "must differ from the origin branch"
	}
	if isTrue(in.IsDefault) && in.scoped() {
		fields["isDefault"] = "a default rule cannot have a scope"
	}
	if len(fields) != 0 {
		return AllocationRuleInput{}, validation("Some fields need attention.", fields)
	}
	return in, nil
}

func (s *Service) validateAllocationScope(ctx context.Context, in AllocationRuleInput) error {
	fields := map[string]any{}
	for _, scope := range []struct {
		field string
		code  *string
		check func(context.Context, string) (bool, error)
	}{
		{"vehicleTypeCode", in.VehicleTypeCode, s.fleet.ActiveVehicleType},
		{"originBranchCode", in.OriginBranchCode, s.branches.LockAssignmentBranch},
		{"destinationBranchCode", in.DestinationBranchCode, s.branches.LockAssignmentBranch},
		{"customerCode", in.CustomerCode, s.repo.activeCustomer},
	} {
		if scope.code == nil {
			continue
		}
		active, err := scope.check(ctx, *scope.code)
		if err != nil && !isNoRows(err) {
			return err
		}
		if !active || isNoRows(err) {
			fields[scope.field] = "choose an active record"
		}
	}
	if len(fields) != 0 {
		return validation("Some fields need attention.", fields)
	}
	return nil
}

func (s *Service) SaveAllocationRule(ctx context.Context, code string, input AllocationRuleInput) (AllocationRule, error) {
	if code != "" && !codes.Validate(codes.BAR, code) {
		return AllocationRule{}, errNotFound
	}
	in, err := validateAllocationRule(input)
	if err != nil {
		return AllocationRule{}, err
	}
	var saved AllocationRule
	err = s.repo.inTx(ctx, func(ctx context.Context) error {
		if err := s.repo.lockAllocationRuleWrites(ctx); err != nil {
			return err
		}
		if code != "" {
			current, err := s.GetAllocationRule(ctx, code)
			if err != nil {
				return err
			}
			if in.IsActive == nil {
				in.IsActive = current.IsActive
			}
			if in.IsDefault == nil {
				in.IsDefault = current.IsDefault
			}
			if isTrue(current.IsDefault) && isTrue(current.IsActive) && (!isTrue(in.IsDefault) || !isTrue(in.IsActive)) {
				return allocationDefaultRequired()
			}
			if isTrue(in.IsDefault) && in.scoped() {
				return validation("A default rule cannot have a scope.", map[string]any{"isDefault": "clear the rule's scope"})
			}
		}
		if err := s.validateAllocationScope(ctx, in); err != nil {
			return err
		}
		actor := basemodel.Actor(ctx)
		if isTrue(in.IsDefault) && (in.IsActive == nil || *in.IsActive) {
			if err := s.repo.demoteOtherAllocationDefaults(ctx, code, actor); err != nil {
				return err
			}
		}
		var saveErr error
		saved, saveErr = s.repo.saveAllocationRule(ctx, code, in, actor)
		return saveErr
	})
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.ConstraintName == "bid_allocation_rules_name_key" {
		return AllocationRule{}, refused(http.StatusConflict, "CONFLICT", "An allocation rule already has that name.")
	}
	return saved, err
}

func (s *Service) DeactivateAllocationRule(ctx context.Context, code string) (AllocationRule, error) {
	var saved AllocationRule
	err := s.repo.inTx(ctx, func(ctx context.Context) error {
		if err := s.repo.lockAllocationRuleWrites(ctx); err != nil {
			return err
		}
		rule, err := s.GetAllocationRule(ctx, code)
		if err != nil {
			return err
		}
		if isTrue(rule.IsDefault) && isTrue(rule.IsActive) {
			return allocationDefaultRequired()
		}
		saved, err = s.repo.deactivateAllocationRule(ctx, code, basemodel.Actor(ctx))
		return err
	})
	return saved, err
}

func allocationDefaultRequired() error {
	return refused(http.StatusConflict, "ALLOCATION_DEFAULT_REQUIRED", "Set another active rule as the default first.")
}

func isTrue(value *bool) bool { return value != nil && *value }

func (s *Service) selectAllocationRule(ctx context.Context, in CreateRequestInput) (AllocationRule, error) {
	rule, err := s.repo.matchAllocationRule(ctx, in)
	if isNoRows(err) {
		return AllocationRule{}, allocationDefaultRequired()
	}
	if err != nil || rule.Code != seedManualRule || deref(rule.Strategy) != strategyManual || in.ApprovalMode == ApprovalManual {
		return rule, err
	}
	// Existing API clients and booking configs keep their approval mode with the original global default.
	legacy, err := s.repo.allocationRule(ctx, legacyAllocationCode(in.ApprovalMode))
	if isNoRows(err) {
		return rule, nil
	}
	if err != nil {
		return AllocationRule{}, err
	}
	if isTrue(legacy.IsActive) && !legacy.scoped() && approvalForStrategy(deref(legacy.Strategy)) == in.ApprovalMode {
		return legacy, nil
	}
	return rule, nil
}

func (s *Service) allocationRuleForRequest(ctx context.Context, q request) (AllocationRule, error) {
	code := deref(q.AllocationRuleCode)
	if code == "" {
		code = legacyAllocationCode(deref(q.ApprovalMode))
	}
	return s.repo.allocationRule(ctx, code)
}

func legacyAllocationCode(mode string) string {
	switch mode {
	case ApprovalAutoFirstAccept:
		return seedFirstRule
	case ApprovalAutoLowestRate:
		return seedLowestRule
	default:
		return seedManualRule
	}
}

func (s *Service) updateLegacyAllocationRule(ctx context.Context, q *request, old request) error {
	current, err := s.allocationRuleForRequest(ctx, old)
	if err != nil {
		return err
	}
	if current.Code != legacyAllocationCode(deref(old.ApprovalMode)) || current.scoped() ||
		approvalForStrategy(deref(current.Strategy)) != deref(old.ApprovalMode) {
		return validation("The allocation rule controls this request's approval mode.", map[string]any{"approvalMode": "set by the allocation rule"})
	}
	desired := deref(q.ApprovalMode)
	rule, err := s.repo.allocationRule(ctx, legacyAllocationCode(desired))
	if err != nil && !isNoRows(err) {
		return err
	}
	if isNoRows(err) || !isTrue(rule.IsActive) || rule.scoped() || approvalForStrategy(deref(rule.Strategy)) != desired {
		return validation("That approval mode has no active rule.", map[string]any{"approvalMode": "choose an available approval mode"})
	}
	q.AllocationRuleCode = &rule.Code
	return nil
}
