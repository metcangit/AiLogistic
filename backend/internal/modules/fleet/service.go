package fleet

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"logistics/internal/rbac"
	"logistics/internal/shared/basemodel"
	"logistics/internal/shared/codes"
	"logistics/internal/shared/emailaddr"
	apperrors "logistics/internal/shared/errors"
)

// Codes the booking flow branches on (see the booking API contract).
var (
	ErrVehicleNotEligible = errors.New("VEHICLE_NOT_ELIGIBLE")
	ErrDriverNotEligible  = errors.New("DRIVER_NOT_ELIGIBLE")
	ErrNotAVendor         = errors.New("account is not linked to a carrier")
)

type Service struct {
	repo *Repository
}

func NewService(repo *Repository) *Service {
	return &Service{repo: repo}
}

// ---- reads ----

func (s *Service) ListVehicleTypes(ctx context.Context) ([]VehicleType, error) {
	list, err := s.repo.listVehicleTypes(ctx)
	return list, wrap("list vehicle types", err)
}

func (s *Service) ListCarriers(ctx context.Context) ([]Carrier, error) {
	list, err := s.repo.listCarriers(ctx)
	return list, wrap("list carriers", err)
}

func (s *Service) GetCarrier(ctx context.Context, code string) (CarrierDetail, error) {
	if !codes.Validate(codes.CRR, code) {
		return CarrierDetail{}, invalid("code must be a carrier code")
	}
	var out CarrierDetail
	c, err := s.repo.getCarrier(ctx, code)
	if err != nil {
		return out, wrap("get carrier", err)
	}
	out.Carrier = c
	if out.Vehicles, err = s.repo.listVehicles(ctx, code, "", false); err != nil {
		return out, err
	}
	if out.Drivers, err = s.repo.listDrivers(ctx, code, false); err != nil {
		return out, err
	}
	out.Users, err = s.repo.carrierUsers(ctx, code)
	return out, err
}

// MyCarrier is the carrier the signed-in vendor acts for.
func (s *Service) MyCarrier(ctx context.Context, userCode string) (Carrier, error) {
	c, err := s.repo.carrierForUser(ctx, userCode)
	if errors.Is(err, pgx.ErrNoRows) {
		return Carrier{}, &publicError{message: "This account is not linked to a carrier. Ask an administrator to link it.", cause: apperrors.ErrForbidden}
	}
	return c, wrap("get vendor carrier", err)
}

func (s *Service) MyVehicles(ctx context.Context, userCode, vehicleTypeCode string) ([]Vehicle, error) {
	c, err := s.MyCarrier(ctx, userCode)
	if err != nil {
		return nil, err
	}
	return s.repo.listVehicles(ctx, c.Code, vehicleTypeCode, true)
}

func (s *Service) MyDrivers(ctx context.Context, userCode string) ([]Driver, error) {
	c, err := s.MyCarrier(ctx, userCode)
	if err != nil {
		return nil, err
	}
	return s.repo.listDrivers(ctx, c.Code, true)
}

// ---- ports used by the booking module ----

// VendorCarrierCode returns the carrier code a vendor account answers bids for.
func (s *Service) VendorCarrierCode(ctx context.Context, userCode string) (string, error) {
	c, err := s.MyCarrier(ctx, userCode)
	return c.Code, err
}

// EligibleCarrierCodes lists active carriers owning an active vehicle of the type.
func (s *Service) EligibleCarrierCodes(ctx context.Context, vehicleTypeCode string) ([]string, error) {
	list, err := s.repo.eligibleCarriers(ctx, vehicleTypeCode)
	if err != nil {
		return nil, err
	}
	out := make([]string, len(list))
	for i, c := range list {
		out[i] = c.Code
	}
	return out, nil
}

// ActiveVehicleType reports whether the code names an active vehicle type.
func (s *Service) ActiveVehicleType(ctx context.Context, code string) (bool, error) {
	if !codes.Validate(codes.VTY, code) {
		return false, nil
	}
	v, err := s.repo.getVehicleType(ctx, code)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return v.IsActive != nil && *v.IsActive, nil
}

// CheckVehicle: the vehicle belongs to the carrier, is active and has the requested type.
func (s *Service) CheckVehicle(ctx context.Context, carrierCode, vehicleCode, vehicleTypeCode string) error {
	if !codes.Validate(codes.VEH, vehicleCode) {
		return ErrVehicleNotEligible
	}
	v, err := s.repo.getVehicle(ctx, vehicleCode)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrVehicleNotEligible
	}
	if err != nil {
		return err
	}
	if deref(v.CarrierCode) != carrierCode || deref(v.VehicleTypeCode) != vehicleTypeCode || v.IsActive == nil || !*v.IsActive {
		return ErrVehicleNotEligible
	}
	return nil
}

// CheckDriver: the driver belongs to the carrier and is active.
func (s *Service) CheckDriver(ctx context.Context, carrierCode, driverCode string) error {
	if !codes.Validate(codes.DRV, driverCode) {
		return ErrDriverNotEligible
	}
	d, err := s.repo.getDriver(ctx, driverCode)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrDriverNotEligible
	}
	if err != nil {
		return err
	}
	if deref(d.CarrierCode) != carrierCode || d.IsActive == nil || !*d.IsActive {
		return ErrDriverNotEligible
	}
	return nil
}

// ---- admin writes ----

func (s *Service) CreateVehicleType(ctx context.Context, in VehicleTypeInput) (VehicleType, error) {
	name, err := requiredText("name", in.Name, 100)
	if err != nil {
		return VehicleType{}, err
	}
	active := true
	v := VehicleType{Name: &name, Description: trimmed(in.Description), IsActive: &active}
	v.Base = basemodel.NewAudit(basemodel.Actor(ctx))
	out, err := s.repo.createVehicleType(ctx, v)
	return out, wrapConflict("create vehicle type", err, "a vehicle type with this name already exists")
}

func (s *Service) CreateCarrier(ctx context.Context, in CarrierInput) (Carrier, error) {
	name, err := requiredText("name", in.Name, 150)
	if err != nil {
		return Carrier{}, err
	}
	if in.ContactEmail != nil && *in.ContactEmail != "" && !emailaddr.Valid(*in.ContactEmail) {
		return Carrier{}, invalid("contactEmail must be a valid email address")
	}
	active := true
	c := Carrier{Name: &name, ContactName: trimmed(in.ContactName), ContactPhone: trimmed(in.ContactPhone), ContactEmail: trimmed(in.ContactEmail), IsActive: &active}
	c.Base = basemodel.NewAudit(basemodel.Actor(ctx))
	out, err := s.repo.createCarrier(ctx, c)
	return out, wrapConflict("create carrier", err, "a carrier with this name already exists")
}

func (s *Service) CreateVehicle(ctx context.Context, carrierCode string, in VehicleInput) (Vehicle, error) {
	if err := s.requireCarrier(ctx, carrierCode); err != nil {
		return Vehicle{}, err
	}
	reg, err := requiredText("registrationNumber", strings.ToUpper(in.RegistrationNumber), 30)
	if err != nil {
		return Vehicle{}, err
	}
	ok, err := s.ActiveVehicleType(ctx, in.VehicleTypeCode)
	if err != nil {
		return Vehicle{}, err
	}
	if !ok {
		return Vehicle{}, invalid("vehicleType must identify an active vehicle type")
	}
	active := true
	v := Vehicle{RegistrationNumber: &reg, VehicleTypeCode: &in.VehicleTypeCode, CarrierCode: &carrierCode, IsActive: &active}
	v.Base = basemodel.NewAudit(basemodel.Actor(ctx))
	out, err := s.repo.createVehicle(ctx, v)
	return out, wrapConflict("create vehicle", err, "a vehicle with this registration number already exists")
}

func (s *Service) CreateDriver(ctx context.Context, carrierCode string, in DriverInput) (Driver, error) {
	if err := s.requireCarrier(ctx, carrierCode); err != nil {
		return Driver{}, err
	}
	name, err := requiredText("name", in.Name, 100)
	if err != nil {
		return Driver{}, err
	}
	active := true
	d := Driver{Name: &name, Phone: trimmed(in.Phone), LicenseNumber: trimmed(in.LicenseNumber), CarrierCode: &carrierCode, IsActive: &active}
	d.Base = basemodel.NewAudit(basemodel.Actor(ctx))
	out, err := s.repo.createDriver(ctx, d)
	return out, wrap("create driver", err)
}

// LinkUser makes a vendor account act for the carrier. The account must be an active vendor.
func (s *Service) LinkUser(ctx context.Context, carrierCode, userCode string) error {
	if !codes.Validate(codes.USR, userCode) {
		return invalid("userCode must be a user code")
	}
	return wrap("link carrier user", s.repo.inTx(ctx, func(ctx context.Context) error {
		if err := s.requireCarrier(ctx, carrierCode); err != nil {
			return err
		}
		role, active, err := s.repo.vendorUser(ctx, userCode)
		if errors.Is(err, pgx.ErrNoRows) {
			return apperrors.ErrNotFound
		}
		if err != nil {
			return err
		}
		if role != rbac.RoleVendor || !active {
			return invalid("only active vendor accounts can be linked to a carrier")
		}
		return s.repo.linkUser(ctx, carrierCode, userCode, basemodel.Actor(ctx))
	}))
}

func (s *Service) UnlinkUser(ctx context.Context, carrierCode, userCode string) error {
	if !codes.Validate(codes.CRR, carrierCode) || !codes.Validate(codes.USR, userCode) {
		return invalid("carrier and user codes are required")
	}
	return wrap("unlink carrier user", s.repo.inTx(ctx, func(ctx context.Context) error {
		removed, err := s.repo.unlinkUser(ctx, carrierCode, userCode)
		if err == nil && !removed {
			return apperrors.ErrNotFound
		}
		return err
	}))
}

func (s *Service) requireCarrier(ctx context.Context, code string) error {
	if !codes.Validate(codes.CRR, code) {
		return invalid("code must be a carrier code")
	}
	c, err := s.repo.getCarrier(ctx, code)
	if errors.Is(err, pgx.ErrNoRows) {
		return apperrors.ErrNotFound
	}
	if err != nil {
		return err
	}
	if c.IsActive == nil || !*c.IsActive {
		return invalid("the carrier is inactive")
	}
	return nil
}

// ---- helpers ----

type publicError struct {
	message string
	cause   error
}

func (e *publicError) Error() string { return e.message }
func (e *publicError) Unwrap() error { return e.cause }

func invalid(message string) error {
	return &publicError{message: message, cause: apperrors.ErrValidation}
}

func requiredText(field, value string, max int) (string, error) {
	v := strings.TrimSpace(value)
	if v == "" || len(v) > max || strings.ContainsRune(v, 0) {
		return "", invalid(fmt.Sprintf("%s is required and must be at most %d characters", field, max))
	}
	return v, nil
}

func trimmed(v *string) *string {
	if v == nil {
		return nil
	}
	t := strings.TrimSpace(*v)
	if t == "" {
		return nil
	}
	return &t
}

func deref(v *string) string {
	if v == nil {
		return ""
	}
	return *v
}

func wrap(op string, err error) error {
	if err == nil {
		return nil
	}
	var pub *publicError
	if errors.As(err, &pub) || errors.Is(err, apperrors.ErrNotFound) || errors.Is(err, apperrors.ErrForbidden) {
		return err
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("%s: %w", op, apperrors.ErrNotFound)
	}
	return fmt.Errorf("%s: %w", op, err)
}

func wrapConflict(op string, err error, message string) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return &publicError{message: message, cause: apperrors.ErrConflict}
	}
	return wrap(op, err)
}
