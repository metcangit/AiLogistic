package bidpriorities

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"logistics/internal/shared/basemodel"
	"logistics/internal/shared/codes"
	apperrors "logistics/internal/shared/errors"
)

type Service struct{ repo *Repository }

func NewService(repo *Repository) *Service { return &Service{repo: repo} }

// NextGroup picks the carriers to send bids to next, using the active allocation criteria:
//
//   - LANE_MATCH: only carriers set up in bid_priorities for the request's origin branch, destination
//     branch and vehicle type (and owning an active vehicle of that type). With no row at all for the
//     lane, the first group falls back to every eligible carrier at priority 1.
//   - PRIORITY_ORDER: the lowest priority number above AfterPriority, all its carriers at once.
//     Simultaneous broadcast uses one group with all matched carriers.
//   - CAPACITY_ON_DATE: carriers without a free vehicle on the pickup day are skipped.
//   - NEAREST_FIRST, FAIR_ROTATION, ACCEPT_RATE: only the best carrier of the group is returned, compared
//     by these criteria in their sequence order; the rest are asked one by one later.
//
// ok is false when nobody is left to ask.
func (s *Service) NextGroup(ctx context.Context, q Query) (Group, bool, error) {
	active, err := s.repo.activeCriteria(ctx)
	if err != nil {
		return Group{}, false, err
	}
	var skipped []Skip
	for range 200 {
		g, ok, err := s.baseGroup(ctx, q)
		if err != nil || !ok {
			return Group{Skipped: skipped}, false, err
		}
		refined, skip, ok, err := s.refine(ctx, q, g, active)
		if err != nil {
			return Group{}, false, err
		}
		skipped = append(skipped, skip...)
		if ok {
			refined.Skipped = skipped
			return refined, true, nil
		}
		// Everyone in this group was skipped: leave them out and look again (the same priority's
		// remaining carriers, else the next priority).
		q.ExcludeCarriers = append(append([]string(nil), q.ExcludeCarriers...), g.CarrierCodes...)
	}
	return Group{Skipped: skipped}, false, nil
}

// baseGroup is the lane match and priority order step.
func (s *Service) baseGroup(ctx context.Context, q Query) (Group, bool, error) {
	rows, err := s.repo.laneRows(ctx, q)
	if err != nil {
		return Group{}, false, err
	}
	if rows == 0 {
		return s.single(ctx, q, s.repo.eligibleCarriers)
	}
	if q.BroadcastMode == BroadcastAllAtOnce {
		return s.single(ctx, q, s.repo.allLaneCarriers)
	}
	return s.repo.nextLaneGroup(ctx, q)
}

// single is the one-group case: only the first call (AfterPriority 0) returns carriers.
func (s *Service) single(ctx context.Context, q Query, find func(context.Context, Query) ([]string, error)) (Group, bool, error) {
	if q.AfterPriority > 0 {
		return Group{}, false, nil
	}
	list, err := find(ctx, q)
	if err != nil || len(list) == 0 {
		return Group{}, false, err
	}
	return Group{Priority: 1, CarrierCodes: list}, true, nil
}

func (s *Service) ListPriorities(ctx context.Context, f PriorityFilter) ([]BidPriority, error) {
	return s.repo.listPriorities(ctx, f)
}

func (s *Service) CreatePriority(ctx context.Context, in PriorityInput) (BidPriority, error) {
	switch {
	case !codes.Validate(codes.BRN, in.OriginBranchCode):
		return BidPriority{}, invalid("originBranchCode must be a branch code")
	case !codes.Validate(codes.BRN, in.DestinationBranchCode):
		return BidPriority{}, invalid("destinationBranchCode must be a branch code")
	case !codes.Validate(codes.VTY, in.VehicleTypeCode):
		return BidPriority{}, invalid("vehicleTypeCode must be a vehicle type code")
	case !codes.Validate(codes.CAR, in.CarrierCode):
		return BidPriority{}, invalid("carrierCode must be a carrier code")
	case in.Priority < 1 || in.Priority > 99:
		return BidPriority{}, invalid("priority must be between 1 and 99")
	}
	if err := s.validatePriorityLane(ctx, in.OriginBranchCode, in.DestinationBranchCode, in.VehicleTypeCode, in.CarrierCode); err != nil {
		return BidPriority{}, err
	}
	active := true
	p := BidPriority{OriginBranchCode: &in.OriginBranchCode, DestinationBranchCode: &in.DestinationBranchCode,
		VehicleTypeCode: &in.VehicleTypeCode, CarrierCode: &in.CarrierCode, Priority: &in.Priority, IsActive: &active}
	p.Base = basemodel.NewAudit(basemodel.Actor(ctx))
	out, err := s.repo.insertPriority(ctx, p)
	return out, conflict(err, "this carrier already has a priority on the lane")
}

func (s *Service) validatePriorityLane(ctx context.Context, origin, destination, vehicleType, carrier string) error {
	for _, c := range []struct{ table, field, code string }{
		{"branches", "originBranchCode", origin}, {"branches", "destinationBranchCode", destination},
		{"vehicle_types", "vehicleTypeCode", vehicleType},
	} {
		ok, err := s.repo.activeCount(ctx, c.table, c.code)
		if err != nil {
			return err
		}
		if !ok {
			return invalid(c.field + " must identify an active record")
		}
	}
	eligibility, err := s.repo.carrierEligibility(ctx, carrier, vehicleType, origin)
	if err != nil {
		return err
	}
	switch {
	case !eligibility.active:
		return invalid("Choose an active carrier.")
	case !eligibility.allowsType:
		return invalid("Add the selected vehicle type to this carrier's allowed vehicle types before setting its priority.")
	case !eligibility.servesOrigin:
		return invalid("Add the origin branch to this carrier's served branches before setting its priority.")
	case !eligibility.hasActiveVehicle:
		return invalid("This carrier needs an active vehicle of the selected type before you can set its priority.")
	default:
		return nil
	}
}

func (s *Service) UpdatePriority(ctx context.Context, code string, in PriorityUpdate) (BidPriority, error) {
	if !codes.Validate(codes.BPR, code) {
		return BidPriority{}, invalid("code must be a bid priority code")
	}
	if in.Priority == nil && in.IsActive == nil {
		return BidPriority{}, invalid("provide priority or isActive")
	}
	if in.Priority != nil && (*in.Priority < 1 || *in.Priority > 99) {
		return BidPriority{}, invalid("priority must be between 1 and 99")
	}
	if in.Priority != nil || (in.IsActive != nil && *in.IsActive) {
		current, err := s.repo.getPriority(ctx, code)
		if err != nil {
			return BidPriority{}, notFound(err)
		}
		if current.OriginBranchCode == nil || current.DestinationBranchCode == nil || current.VehicleTypeCode == nil || current.CarrierCode == nil {
			return BidPriority{}, invalid("This priority is missing its lane or carrier.")
		}
		if err := s.validatePriorityLane(ctx, *current.OriginBranchCode, *current.DestinationBranchCode, *current.VehicleTypeCode, *current.CarrierCode); err != nil {
			return BidPriority{}, err
		}
	}
	out, err := s.repo.updatePriority(ctx, code, in, basemodel.Actor(ctx))
	return out, notFound(err)
}

func (s *Service) ListCriteria(ctx context.Context) ([]Criteria, error) {
	list, err := s.repo.listCriteria(ctx)
	for i := range list {
		list[i] = withRemovable(list[i])
	}
	return list, err
}

func (s *Service) UpdateCriteria(ctx context.Context, code string, in CriteriaUpdate) (Criteria, error) {
	if !codes.Validate(codes.BAC, code) {
		return Criteria{}, invalid("code must be an allocation criteria code")
	}
	if in.Sequence == nil && in.IsActive == nil {
		return Criteria{}, invalid("provide sequence or isActive")
	}
	if in.Sequence != nil && *in.Sequence < 1 {
		return Criteria{}, invalid("sequence must be 1 or more")
	}
	if in.IsActive != nil && !*in.IsActive {
		current, err := s.repo.getCriteria(ctx, code)
		if err != nil {
			return Criteria{}, notFound(err)
		}
		if kind := deref(current.CriteriaType); kind == CriteriaLaneMatch || kind == CriteriaPriorityOrder {
			return Criteria{}, invalid("Lane match and priority order are always on. Choose All at once in Bid broadcast to ask all eligible carriers together.")
		}
	}
	out, err := s.repo.updateCriteria(ctx, code, in, basemodel.Actor(ctx))
	return withRemovable(out), notFound(err)
}

type publicError struct {
	message string
	cause   error
}

func (e *publicError) Error() string { return e.message }
func (e *publicError) Unwrap() error { return e.cause }

func invalid(message string) error {
	return &publicError{message: message, cause: apperrors.ErrValidation}
}

func conflict(err error, message string) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return &publicError{message: message, cause: apperrors.ErrConflict}
	}
	return err
}

func notFound(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("bid priority: %w", apperrors.ErrNotFound)
	}
	return err
}
