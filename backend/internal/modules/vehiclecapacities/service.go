package vehiclecapacities

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"logistics/internal/rbac"
	"logistics/internal/shared/basemodel"
	"logistics/internal/shared/codes"
	"logistics/internal/shared/dates"
	apperrors "logistics/internal/shared/errors"
)

type store interface {
	inTransaction(context.Context, func(context.Context) error) error
	lock(ctx context.Context, carrierCode, vehicleTypeCode string) error
	userCarrier(ctx context.Context, userCode string) (string, error)
	isActive(ctx context.Context, table, code string) (bool, error)
	overlaps(ctx context.Context, c Capacity, exceptCode string) (bool, error)
	list(context.Context, Filter) ([]Capacity, error)
	get(ctx context.Context, code string) (Capacity, error)
	insert(context.Context, Capacity) (string, error)
	update(ctx context.Context, code string, c Capacity) error
	deactivate(ctx context.Context, code, actor string) error
}

type Service struct {
	repo     store
	location *time.Location // decides which calendar day "today" is
	now      func() time.Time
}

func NewService(repo *Repository, location *time.Location) *Service {
	return &Service{repo: repo, location: location, now: time.Now}
}

func (s *Service) today() string { return s.now().In(s.location).Format(time.DateOnly) }

// List returns active entries, soonest first.
func (s *Service) List(ctx context.Context, caller Caller, f Filter) ([]Capacity, error) {
	switch {
	case f.CarrierCode != "" && !codes.Validate(codes.CAR, f.CarrierCode):
		return nil, invalid("carrierCode must be a carrier code")
	case f.VehicleTypeCode != "" && !codes.Validate(codes.VTY, f.VehicleTypeCode):
		return nil, invalid("vehicleTypeCode must be a vehicle type code")
	}
	for _, d := range []struct{ field, value string }{{"from", f.From}, {"to", f.To}} {
		if _, err := dates.Parse(d.value); d.value != "" && err != nil {
			return nil, invalid(d.field + " must be a date in YYYY-MM-DD format")
		}
	}
	own, err := s.ownCarrier(ctx, caller)
	if err != nil {
		return nil, err
	}
	if own != "" {
		if f.CarrierCode != "" && f.CarrierCode != own {
			return nil, forbidden("you can only see your own carrier's capacity")
		}
		f.CarrierCode = own
	}
	if !f.IncludePast {
		if today := s.today(); f.From < today {
			f.From = today
		}
	}
	return s.repo.list(ctx, f)
}

func (s *Service) Get(ctx context.Context, caller Caller, code string) (Capacity, error) {
	if !codes.Validate(codes.VCP, code) {
		return Capacity{}, invalid("code must be a vehicle capacity code")
	}
	own, err := s.ownCarrier(ctx, caller)
	if err != nil {
		return Capacity{}, err
	}
	c, err := s.repo.get(ctx, code)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && own != "" && value(c.CarrierCode) != own) {
		return Capacity{}, notFound()
	}
	return c, err
}

// Create records capacity for future dates only.
func (s *Service) Create(ctx context.Context, caller Caller, in Input) (Capacity, error) {
	own, err := s.ownCarrier(ctx, caller)
	if err != nil {
		return Capacity{}, err
	}
	if own != "" {
		if in.CarrierCode != "" && in.CarrierCode != own {
			return Capacity{}, forbidden("you can only add capacity for your own carrier")
		}
		in.CarrierCode = own
	}
	if err := s.validate(in); err != nil {
		return Capacity{}, err
	}
	active := true
	c := fromInput(in)
	c.IsActive = &active
	c.Base = basemodel.NewAudit(basemodel.Actor(ctx))
	var code string
	err = s.repo.inTransaction(ctx, func(ctx context.Context) error {
		if err := s.check(ctx, c, ""); err != nil {
			return err
		}
		code, err = s.repo.insert(ctx, c)
		return err
	})
	if err != nil {
		return Capacity{}, err
	}
	return s.repo.get(ctx, code)
}

// Update replaces the dates, vehicle type and count of an entry that has not started yet.
func (s *Service) Update(ctx context.Context, caller Caller, code string, in Input) (Capacity, error) {
	current, err := s.Get(ctx, caller, code)
	if err != nil {
		return Capacity{}, err
	}
	carrier := value(current.CarrierCode)
	switch {
	case !isTrue(current.IsActive):
		return Capacity{}, conflict("this entry was removed")
	case value(current.FromDate) <= s.today():
		return Capacity{}, conflict("this entry has already started and cannot be changed")
	case in.CarrierCode != "" && in.CarrierCode != carrier:
		return Capacity{}, invalid("carrierCode cannot be changed")
	}
	in.CarrierCode = carrier
	if err := s.validate(in); err != nil {
		return Capacity{}, err
	}
	c := fromInput(in)
	c.Touch(basemodel.Actor(ctx))
	err = s.repo.inTransaction(ctx, func(ctx context.Context) error {
		if err := s.check(ctx, c, code); err != nil {
			return err
		}
		return s.repo.update(ctx, code, c)
	})
	if err != nil {
		return Capacity{}, err
	}
	return s.repo.get(ctx, code)
}

// Delete deactivates an entry; rows are never removed. Entries that are already over stay as a record.
func (s *Service) Delete(ctx context.Context, caller Caller, code string) (Capacity, error) {
	current, err := s.Get(ctx, caller, code)
	if err != nil {
		return Capacity{}, err
	}
	switch {
	case !isTrue(current.IsActive):
		return current, nil
	case value(current.ToDate) < s.today():
		return Capacity{}, conflict("this entry is already over and cannot be removed")
	}
	if err := s.repo.deactivate(ctx, code, basemodel.Actor(ctx)); err != nil {
		return Capacity{}, err
	}
	return s.repo.get(ctx, code)
}

// ownCarrier is the carrier a vendor or field executive is limited to; "" means every carrier, which only
// office staff get. Any other role (a customer, say) sees nothing, even if it is later given capacities:read.
func (s *Service) ownCarrier(ctx context.Context, caller Caller) (string, error) {
	switch caller.Role {
	case rbac.RoleAdmin, rbac.RoleManager, rbac.RoleDispatcher:
		return "", nil
	case rbac.RoleVendor, rbac.RoleDriver:
	default:
		return "", forbidden("your role cannot view vehicle capacity")
	}
	carrier, err := s.repo.userCarrier(ctx, caller.UserCode)
	if err != nil {
		return "", err
	}
	if carrier == "" {
		return "", forbidden("this account is not linked to a carrier")
	}
	return carrier, nil
}

func (s *Service) validate(in Input) error {
	switch {
	case !codes.Validate(codes.CAR, in.CarrierCode):
		return invalid("carrierCode must be a carrier code")
	case !codes.Validate(codes.VTY, in.VehicleTypeCode):
		return invalid("vehicleTypeCode must be a vehicle type code")
	case in.Count < 1 || in.Count > MaxCount:
		return invalid(fmt.Sprintf("count must be between 1 and %d", MaxCount))
	}
	if _, err := dates.Parse(in.FromDate); err != nil {
		return invalid("fromDate must be a date in YYYY-MM-DD format")
	}
	if _, err := dates.Parse(in.ToDate); err != nil {
		return invalid("toDate must be a date in YYYY-MM-DD format")
	}
	// YYYY-MM-DD strings sort the same way as the dates they name.
	if in.FromDate <= s.today() {
		return invalid("fromDate must be after today")
	}
	if in.ToDate < in.FromDate {
		return invalid("toDate must be on or after fromDate")
	}
	return nil
}

// check verifies references and refuses a second entry covering the same days, which would count vehicles twice.
func (s *Service) check(ctx context.Context, c Capacity, exceptCode string) error {
	carrier, vehicleType := value(c.CarrierCode), value(c.VehicleTypeCode)
	for _, ref := range []struct{ table, field, code string }{
		{"carriers", "carrierCode", carrier}, {"vehicle_types", "vehicleTypeCode", vehicleType},
	} {
		ok, err := s.repo.isActive(ctx, ref.table, ref.code)
		if err != nil {
			return err
		}
		if !ok {
			return invalid(ref.field + " must identify an active record")
		}
	}
	if err := s.repo.lock(ctx, carrier, vehicleType); err != nil {
		return err
	}
	taken, err := s.repo.overlaps(ctx, c, exceptCode)
	if err != nil {
		return err
	}
	if taken {
		return conflict("capacity for this vehicle type is already recorded for some of these dates")
	}
	return nil
}

func fromInput(in Input) Capacity {
	return Capacity{CarrierCode: &in.CarrierCode, VehicleTypeCode: &in.VehicleTypeCode,
		FromDate: &in.FromDate, ToDate: &in.ToDate, Count: &in.Count}
}

func value(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func isTrue(b *bool) bool { return b != nil && *b }

type publicError struct {
	message string
	cause   error
}

func (e *publicError) Error() string { return e.message }
func (e *publicError) Unwrap() error { return e.cause }

func invalid(message string) error   { return &publicError{message, apperrors.ErrValidation} }
func conflict(message string) error  { return &publicError{message, apperrors.ErrConflict} }
func forbidden(message string) error { return &publicError{message, apperrors.ErrForbidden} }
func notFound() error                { return &publicError{"vehicle capacity not found", apperrors.ErrNotFound} }
