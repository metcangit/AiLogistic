package userbranches

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"logistics/internal/modules/locations"
	"logistics/internal/modules/users"
	"logistics/internal/shared/basemodel"
	"logistics/internal/shared/codes"
	apperrors "logistics/internal/shared/errors"
)

type UserPort interface {
	GetByCode(context.Context, string) (users.User, error)
	AuthorizeCityAssignment(context.Context, string) (bool, error)
	AuthorizeBranchAssignment(context.Context, string, func(context.Context, string, string) (bool, error)) (bool, error)
	SetAssignedCity(context.Context, string, string) error
}

type LocationPort interface {
	LockAssignmentCity(context.Context, string) (bool, error)
	LockAssignmentBranch(context.Context, string) (bool, error)
	BranchAssignmentDetails(context.Context, []string) ([]locations.BranchAssignmentDetails, error)
}

type assignmentStore interface {
	inTx(context.Context, func(context.Context) error) error
	inReadSnapshot(context.Context, func(context.Context) error) error
	list(context.Context, string) ([]Assignment, error)
	insert(context.Context, Assignment) (Assignment, error)
	clearOtherDefault(context.Context, string, string) error
	setDefault(context.Context, string, string) error
	remove(context.Context, string, string) (bool, error)
	shareBranch(context.Context, string, string) (bool, error)
}

type Service struct {
	repo      assignmentStore
	users     UserPort
	locations LocationPort
}

func NewService(repo assignmentStore, accounts UserPort, locations LocationPort) *Service {
	return &Service{repo: repo, users: accounts, locations: locations}
}

func (s *Service) AssignCity(ctx context.Context, userCode, cityCode string) error {
	if err := validateCodes(userCode, codes.CTY, cityCode); err != nil {
		return err
	}
	err := s.repo.inTx(ctx, func(ctx context.Context) error {
		if err := requireActiveUser(s.users.AuthorizeCityAssignment(ctx, userCode)); err != nil {
			return err
		}
		active, err := s.locations.LockAssignmentCity(ctx, cityCode)
		if err := requireActiveLocation(active, err, "cityCode"); err != nil {
			return err
		}
		return s.users.SetAssignedCity(ctx, userCode, cityCode)
	})
	return assignmentError("assign city", err)
}

func (s *Service) ListBranches(ctx context.Context, userCode string) ([]AssignedBranch, error) {
	if !codes.Validate(codes.USR, userCode) {
		return nil, invalid("code must be a user code")
	}
	if _, err := s.users.GetByCode(ctx, userCode); err != nil {
		return nil, assignmentError("get assignment user", err)
	}
	return s.BranchContext(ctx, userCode)
}

func (s *Service) BranchContext(ctx context.Context, userCode string) ([]AssignedBranch, error) {
	var result []AssignedBranch
	err := s.repo.inReadSnapshot(ctx, func(ctx context.Context) error {
		var err error
		result, err = s.branchContext(ctx, userCode)
		return err
	})
	return result, err
}

func (s *Service) branchContext(ctx context.Context, userCode string) ([]AssignedBranch, error) {
	assignments, err := s.repo.list(ctx, userCode)
	if err != nil {
		return nil, assignmentError("list branch assignments", err)
	}
	result := make([]AssignedBranch, len(assignments))
	if len(assignments) == 0 {
		return result, nil
	}
	branchCodes := make([]string, len(assignments))
	for i, a := range assignments {
		branchCodes[i] = a.BranchCode
	}
	details, err := s.locations.BranchAssignmentDetails(ctx, branchCodes)
	if err != nil {
		return nil, assignmentError("read assigned branch details", err)
	}
	byCode := make(map[string]locations.BranchAssignmentDetails, len(details))
	for _, branch := range details {
		byCode[branch.Code] = branch
	}

	fallback, preferred := -1, -1
	for i, a := range assignments {
		result[i].BranchCode = a.BranchCode
		branch, ok := byCode[a.BranchCode]
		if !ok {
			continue
		}
		result[i].Name = branch.Name
		result[i].CityCode = branch.CityCode
		result[i].City = branch.City
		result[i].Timezone = &branch.Timezone
		result[i].Active = branch.Active
		if branch.Active {
			if fallback == -1 {
				fallback = i
			}
			if a.IsDefault {
				preferred = i
			}
		}
	}
	if preferred == -1 {
		preferred = fallback
	}
	if preferred != -1 {
		result[preferred].IsDefault = true
	}
	return result, nil
}

func (s *Service) ResolveActiveBranch(ctx context.Context, userCode, requestedCode string) (code, timezone string, err error) {
	branches, err := s.BranchContext(ctx, userCode)
	if err != nil {
		return "", "", err
	}
	for _, b := range branches {
		if b.Active && (b.BranchCode == requestedCode || (requestedCode == "" && b.IsDefault)) {
			return b.BranchCode, *b.Timezone, nil
		}
	}
	if requestedCode != "" {
		return "", "", apperrors.ErrForbidden
	}
	return "", "", nil
}

func (s *Service) AssignBranch(ctx context.Context, userCode string, input AssignBranchInput) (Assignment, error) {
	if err := validateCodes(userCode, codes.BRN, input.BranchCode); err != nil {
		return Assignment{}, err
	}
	var result Assignment
	err := s.repo.inTx(ctx, func(ctx context.Context) error {
		if err := requireActiveUser(s.users.AuthorizeBranchAssignment(ctx, userCode, s.repo.shareBranch)); err != nil {
			return err
		}
		active, err := s.locations.LockAssignmentBranch(ctx, input.BranchCode)
		if err := requireActiveLocation(active, err, "branchCode"); err != nil {
			return err
		}
		assignments, err := s.repo.list(ctx, userCode)
		if err != nil {
			return err
		}
		isDefault := input.IsDefault || len(assignments) == 0
		if isDefault {
			if err := s.repo.clearOtherDefault(ctx, userCode, input.BranchCode); err != nil {
				return err
			}
		}
		result, err = s.repo.insert(ctx, Assignment{
			Base: basemodel.NewAudit(basemodel.Actor(ctx)), UserCode: userCode,
			BranchCode: input.BranchCode, IsDefault: isDefault,
		})
		return err
	})
	return result, assignmentError("assign branch", err)
}

func (s *Service) SwitchDefault(ctx context.Context, userCode, branchCode string) error {
	if err := validateCodes(userCode, codes.BRN, branchCode); err != nil {
		return err
	}
	err := s.repo.inTx(ctx, func(ctx context.Context) error {
		if _, err := s.users.AuthorizeBranchAssignment(ctx, userCode, s.repo.shareBranch); err != nil {
			return err
		}
		assignments, err := s.repo.list(ctx, userCode)
		if err != nil {
			return err
		}
		if !slices.ContainsFunc(assignments, func(a Assignment) bool { return a.BranchCode == branchCode }) {
			return apperrors.ErrNotFound
		}
		active, err := s.locations.LockAssignmentBranch(ctx, branchCode)
		if err := requireActiveLocation(active, err, "branchCode"); err != nil {
			return err
		}
		if err := s.repo.clearOtherDefault(ctx, userCode, branchCode); err != nil {
			return err
		}
		return s.repo.setDefault(ctx, userCode, branchCode)
	})
	return assignmentError("switch default branch", err)
}

func (s *Service) RemoveBranch(ctx context.Context, userCode, branchCode string) error {
	if err := validateCodes(userCode, codes.BRN, branchCode); err != nil {
		return err
	}
	err := s.repo.inTx(ctx, func(ctx context.Context) error {
		if _, err := s.users.AuthorizeBranchAssignment(ctx, userCode, s.repo.shareBranch); err != nil {
			return err
		}
		wasDefault, err := s.repo.remove(ctx, userCode, branchCode)
		if err != nil || !wasDefault {
			return err
		}
		remaining, err := s.repo.list(ctx, userCode)
		if err != nil || len(remaining) == 0 {
			return err
		}
		return s.repo.setDefault(ctx, userCode, remaining[0].BranchCode)
	})
	return assignmentError("remove branch assignment", err)
}

func validateCodes(userCode, locationPrefix, locationCode string) error {
	if !codes.Validate(codes.USR, userCode) {
		return invalid("code must be a user code")
	}
	if !codes.Validate(locationPrefix, locationCode) {
		if locationPrefix == codes.CTY {
			return invalid("cityCode must be a city code")
		}
		return invalid("branchCode must be a branch code")
	}
	return nil
}

func requireActiveUser(active bool, err error) error {
	if err == nil && !active {
		return invalid("user must be active")
	}
	return err
}

func requireActiveLocation(active bool, err error, field string) error {
	if errors.Is(err, apperrors.ErrNotFound) || errors.Is(err, pgx.ErrNoRows) {
		return invalid(field + " must identify an existing location")
	}
	if err == nil && !active {
		return invalid(field + " must identify an active location")
	}
	return err
}

type validationError string

func (e validationError) Error() string { return string(e) }
func (e validationError) Unwrap() error { return apperrors.ErrValidation }

func invalid(message string) error { return validationError(message) }

func assignmentError(operation string, err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		err = apperrors.ErrNotFound
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		err = apperrors.ErrConflict
	}
	return fmt.Errorf("%s: %w", operation, err)
}
