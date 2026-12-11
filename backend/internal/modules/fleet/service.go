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

// ListAllVehicles returns every carrier's vehicles, active or not, for the vehicle master screen.
func (s *Service) ListAllVehicles(ctx context.Context) ([]Vehicle, error) {
	list, err := s.repo.listAllVehicles(ctx)
	return list, wrap("list vehicles", err)
}

func (s *Service) ListCarriers(ctx context.Context) ([]Carrier, error) {
	list, err := s.repo.listCarriers(ctx)
	return list, wrap("list carriers", err)
}

func (s *Service) GetCarrier(ctx context.Context, code string) (CarrierDetail, error) {
	if !codes.Validate(codes.CAR, code) {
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
	if out.FieldExecutives, err = s.repo.listFieldExecutives(ctx, code, false); err != nil {
		return out, err
	}
	out.Users, err = s.repo.vendorAccounts(ctx, code)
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

// MyFieldExecutives are the active field executives of the signed-in vendor's carrier.
func (s *Service) MyFieldExecutives(ctx context.Context, userCode string) ([]FieldExecutive, error) {
	c, err := s.MyCarrier(ctx, userCode)
	if err != nil {
		return nil, err
	}
	return s.repo.listFieldExecutives(ctx, c.Code, true)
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

// VehicleForBooking returns the code of the carrier's vehicle with this registration, adding the vehicle to the
// carrier's fleet when no vehicle has it yet. Spaces and letter case are ignored when matching. A registration that
// belongs to another carrier, another vehicle type or a switched-off vehicle is not eligible.
func (s *Service) VehicleForBooking(ctx context.Context, carrierCode, registration, vehicleTypeCode string) (string, bool, error) {
	v, err := s.repo.findVehicleByRegistration(ctx, registration)
	if err == nil {
		if deref(v.CarrierCode) != carrierCode || deref(v.VehicleTypeCode) != vehicleTypeCode || v.IsActive == nil || !*v.IsActive {
			return "", false, ErrVehicleNotEligible
		}
		return v.Code, false, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return "", false, err
	}
	created, err := s.CreateVehicle(ctx, carrierCode, VehicleInput{RegistrationNumber: registration, VehicleTypeCode: vehicleTypeCode})
	if err != nil {
		return "", false, err
	}
	return created.Code, true, nil
}

// CheckDriver: the driver or helper is an active field executive of the carrier.
func (s *Service) CheckDriver(ctx context.Context, carrierCode, userCode string) error {
	if !codes.Validate(codes.USR, userCode) {
		return ErrDriverNotEligible
	}
	d, err := s.repo.getFieldExecutive(ctx, userCode)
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

// UpdateVehicleType renames a vehicle type, changes its description or switches it on or off. A type that is
// switched off can no longer be chosen for new requests, vehicles or carriers; existing records keep it.
func (s *Service) UpdateVehicleType(ctx context.Context, code string, in VehicleTypePatch) (VehicleType, error) {
	if !codes.Validate(codes.VTY, code) {
		return VehicleType{}, invalid("code must be a vehicle type code")
	}
	var cols []column
	if in.Name != nil {
		name, err := requiredText("name", *in.Name, 100)
		if err != nil {
			return VehicleType{}, err
		}
		cols = append(cols, column{"name", name})
	}
	if in.Description.Set {
		v := trimmed(in.Description.Value)
		if v != nil && strings.ContainsRune(*v, 0) {
			return VehicleType{}, invalid("description must be text")
		}
		cols = append(cols, column{"description", v})
	}
	if in.IsActive != nil {
		cols = append(cols, column{"is_active", *in.IsActive})
	}
	if len(cols) == 0 {
		return VehicleType{}, invalid("provide at least one field to change")
	}
	out, err := s.repo.updateVehicleType(ctx, code, cols, basemodel.Actor(ctx))
	return out, wrapConflict("update vehicle type", err, "a vehicle type with this name already exists")
}

func (s *Service) CreateCarrier(ctx context.Context, in CarrierInput) (Carrier, error) {
	name, err := requiredText("name", in.Name, 150)
	if err != nil {
		return Carrier{}, err
	}
	if in.ContactEmail != nil && *in.ContactEmail != "" && !emailaddr.Valid(*in.ContactEmail) {
		return Carrier{}, invalid("contactEmail must be a valid email address")
	}
	if in.BackupEmail != nil && *in.BackupEmail != "" && !emailaddr.Valid(*in.BackupEmail) {
		return Carrier{}, invalid("backupEmail must be a valid email address")
	}
	vehicleTypes, err := uniqueCodes("vehicleTypeCodes", codes.VTY, in.VehicleTypeCodes)
	if err != nil {
		return Carrier{}, err
	}
	branches, err := uniqueCodes("branchCodes", codes.BRN, in.BranchCodes)
	if err != nil {
		return Carrier{}, err
	}
	active := true
	c := Carrier{Name: &name, ContactName: trimmed(in.ContactName), ContactPhone: trimmed(in.ContactPhone), ContactEmail: trimmed(in.ContactEmail),
		BackupEmail: trimmed(in.BackupEmail), VehicleTypeCodes: vehicleTypes, BranchCodes: branches, IsActive: &active}
	c.Base = basemodel.NewAudit(basemodel.Actor(ctx))
	var out Carrier
	err = s.repo.inTx(ctx, func(ctx context.Context) error {
		if n, err := s.repo.activeVehicleTypes(ctx, vehicleTypes); err != nil {
			return err
		} else if n != len(vehicleTypes) {
			return invalid("vehicleTypeCodes must all identify active vehicle types")
		}
		if n, err := s.repo.activeBranches(ctx, branches); err != nil {
			return err
		} else if n != len(branches) {
			return invalid("branchCodes must all identify active branches")
		}
		var err error
		out, err = s.repo.createCarrier(ctx, c)
		return err
	})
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
	for field, v := range map[string]*float64{"length": in.Length, "breadth": in.Breadth, "capacity": in.Capacity} {
		if v != nil && (*v <= 0 || *v >= 1e6) {
			return Vehicle{}, invalid(field + " must be above zero")
		}
	}
	trailers, err := trailerNumbers(in.TrailerNumbers)
	if err != nil {
		return Vehicle{}, err
	}
	ok, err := s.ActiveVehicleType(ctx, in.VehicleTypeCode)
	if err != nil {
		return Vehicle{}, err
	}
	if !ok {
		return Vehicle{}, invalid("vehicleTypeCode must identify an active vehicle type")
	}
	active := true
	v := Vehicle{RegistrationNumber: &reg, VehicleTypeCode: &in.VehicleTypeCode, CarrierCode: &carrierCode,
		Length: in.Length, Breadth: in.Breadth, Capacity: in.Capacity, TrailerNumbers: trailers, IsActive: &active}
	v.Base = basemodel.NewAudit(basemodel.Actor(ctx))
	var out Vehicle
	err = s.repo.inTx(ctx, func(ctx context.Context) error {
		var err error
		if out, err = s.repo.createVehicle(ctx, v); err != nil {
			return err
		}
		// The carrier's vehicle types limit which bids it gets; a vehicle of a new type adds that type to a non-empty list.
		return s.repo.addCarrierVehicleType(ctx, carrierCode, in.VehicleTypeCode, basemodel.Actor(ctx))
	})
	return out, wrapConflict("create vehicle", err, "a vehicle with this registration number already exists")
}

// UpdateCarrier changes a carrier's details, its vehicle types and branches (which limit the bids it gets),
// or switches it off and on. A switched-off carrier gets no new bids.
func (s *Service) UpdateCarrier(ctx context.Context, code string, in CarrierPatch) (Carrier, error) {
	if !codes.Validate(codes.CAR, code) {
		return Carrier{}, invalid("code must be a carrier code")
	}
	var cols []column
	if in.Name != nil {
		name, err := requiredText("name", *in.Name, 150)
		if err != nil {
			return Carrier{}, err
		}
		cols = append(cols, column{"name", name})
	}
	for _, f := range []struct {
		field, col string
		v          optional[string]
		email      bool
	}{
		{"contactName", "contact_name", in.ContactName, false}, {"contactPhone", "contact_phone", in.ContactPhone, false},
		{"contactEmail", "contact_email", in.ContactEmail, true}, {"backupEmail", "backup_email", in.BackupEmail, true},
	} {
		if !f.v.Set {
			continue
		}
		v := trimmed(f.v.Value)
		if v != nil && (len(*v) > 150 || strings.ContainsRune(*v, 0)) {
			return Carrier{}, invalid(f.field + " must be at most 150 characters")
		}
		if f.email && v != nil && !emailaddr.Valid(*v) {
			return Carrier{}, invalid(f.field + " must be a valid email address")
		}
		cols = append(cols, column{f.col, v})
	}
	var vehicleTypes, branches []string
	if in.VehicleTypeCodes != nil {
		var err error
		if vehicleTypes, err = uniqueCodes("vehicleTypeCodes", codes.VTY, *in.VehicleTypeCodes); err != nil {
			return Carrier{}, err
		}
		cols = append(cols, column{"vehicle_type_codes", vehicleTypes})
	}
	if in.BranchCodes != nil {
		var err error
		if branches, err = uniqueCodes("branchCodes", codes.BRN, *in.BranchCodes); err != nil {
			return Carrier{}, err
		}
		cols = append(cols, column{"branch_codes", branches})
	}
	if in.IsActive != nil {
		cols = append(cols, column{"is_active", *in.IsActive})
	}
	if len(cols) == 0 {
		return Carrier{}, invalid("provide at least one field to change")
	}
	var out Carrier
	err := s.repo.inTx(ctx, func(ctx context.Context) error {
		if _, err := s.repo.getCarrier(ctx, code); errors.Is(err, pgx.ErrNoRows) {
			return apperrors.ErrNotFound
		} else if err != nil {
			return err
		}
		if n, err := s.repo.activeVehicleTypes(ctx, vehicleTypes); err != nil {
			return err
		} else if n != len(vehicleTypes) {
			return invalid("vehicleTypeCodes must all identify active vehicle types")
		}
		if n, err := s.repo.activeBranches(ctx, branches); err != nil {
			return err
		} else if n != len(branches) {
			return invalid("branchCodes must all identify active branches")
		}
		var err error
		out, err = s.repo.updateCarrier(ctx, code, cols, basemodel.Actor(ctx))
		return err
	})
	return out, wrapConflict("update carrier", err, "a carrier with this name already exists")
}

// UpdateVehicle changes a vehicle or switches it off and on. A switched-off vehicle is not offered for new
// bookings, and a carrier with no active vehicle of a type gets no bids for it. A new type is added to the
// carrier's vehicle types when it lists any, as when a vehicle is added.
func (s *Service) UpdateVehicle(ctx context.Context, code string, in VehiclePatch) (Vehicle, error) {
	if !codes.Validate(codes.VEH, code) {
		return Vehicle{}, invalid("code must be a vehicle code")
	}
	var cols []column
	if in.RegistrationNumber != nil {
		reg, err := requiredText("registrationNumber", strings.ToUpper(*in.RegistrationNumber), 30)
		if err != nil {
			return Vehicle{}, err
		}
		cols = append(cols, column{"registration_number", reg})
	}
	if in.VehicleTypeCode != nil {
		ok, err := s.ActiveVehicleType(ctx, *in.VehicleTypeCode)
		if err != nil {
			return Vehicle{}, err
		}
		if !ok {
			return Vehicle{}, invalid("vehicleTypeCode must identify an active vehicle type")
		}
		cols = append(cols, column{"vehicle_type_code", *in.VehicleTypeCode})
	}
	for _, f := range []struct {
		field string
		v     optional[float64]
	}{{"length", in.Length}, {"breadth", in.Breadth}, {"capacity", in.Capacity}} {
		if !f.v.Set {
			continue
		}
		if f.v.Value != nil && (*f.v.Value <= 0 || *f.v.Value >= 1e6) {
			return Vehicle{}, invalid(f.field + " must be above zero")
		}
		cols = append(cols, column{f.field, f.v.Value})
	}
	if in.TrailerNumbers != nil {
		trailers, err := trailerNumbers(*in.TrailerNumbers)
		if err != nil {
			return Vehicle{}, err
		}
		cols = append(cols, column{"trailer_numbers", trailers})
	}
	if in.IsActive != nil {
		cols = append(cols, column{"is_active", *in.IsActive})
	}
	if len(cols) == 0 {
		return Vehicle{}, invalid("provide at least one field to change")
	}
	var out Vehicle
	err := s.repo.inTx(ctx, func(ctx context.Context) error {
		before, err := s.repo.getVehicle(ctx, code)
		if errors.Is(err, pgx.ErrNoRows) {
			return apperrors.ErrNotFound
		} else if err != nil {
			return err
		}
		if out, err = s.repo.updateVehicle(ctx, code, cols, basemodel.Actor(ctx)); err != nil {
			return err
		}
		if in.VehicleTypeCode != nil && *in.VehicleTypeCode != deref(before.VehicleTypeCode) {
			return s.repo.addCarrierVehicleType(ctx, deref(out.CarrierCode), *in.VehicleTypeCode, basemodel.Actor(ctx))
		}
		return nil
	})
	return out, wrapConflict("update vehicle", err, "a vehicle with this registration number already exists")
}

// LinkUser sets users.carrier_code: a vendor account acts for the carrier, a field executive drives for it.
// The account must be active and be a vendor or a field executive.
func (s *Service) LinkUser(ctx context.Context, carrierCode, userCode string) error {
	if !codes.Validate(codes.USR, userCode) {
		return invalid("userCode must be a user code")
	}
	return wrap("link carrier user", s.repo.inTx(ctx, func(ctx context.Context) error {
		if err := s.requireCarrier(ctx, carrierCode); err != nil {
			return err
		}
		role, userType, active, err := s.repo.linkableUser(ctx, userCode)
		if errors.Is(err, pgx.ErrNoRows) {
			return apperrors.ErrNotFound
		}
		if err != nil {
			return err
		}
		fieldExecutive := userType != nil && *userType == "FIELD_EXECUTIVE"
		if (role != rbac.RoleVendor && !fieldExecutive) || !active {
			return invalid("only active vendor or field executive accounts can be linked to a carrier")
		}
		return s.repo.linkUser(ctx, carrierCode, userCode, basemodel.Actor(ctx))
	}))
}

// CarrierIsActive lets the users module check a vendor's carrier (users.CarrierChecker).
func (s *Service) CarrierIsActive(ctx context.Context, code string) (bool, error) {
	return s.repo.carrierActive(ctx, code)
}

func (s *Service) requireCarrier(ctx context.Context, code string) error {
	if !codes.Validate(codes.CAR, code) {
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

// uniqueCodes validates, trims and de-duplicates a list of codes with the given prefix.
func uniqueCodes(field, prefix string, in []string) ([]string, error) {
	out := []string{}
	seen := map[string]bool{}
	for _, c := range in {
		c = strings.TrimSpace(c)
		if !codes.Validate(prefix, c) {
			return nil, invalid(field + " must only contain " + prefix + " codes")
		}
		if !seen[c] {
			seen[c] = true
			out = append(out, c)
		}
	}
	return out, nil
}

// trailerNumbers trims, upper-cases and de-duplicates trailer numbers (at most 10, each up to 30 characters).
func trailerNumbers(in []string) ([]string, error) {
	out := []string{}
	seen := map[string]bool{}
	for _, t := range in {
		t = strings.ToUpper(strings.TrimSpace(t))
		if t == "" || len(t) > 30 || strings.ContainsRune(t, 0) {
			return nil, invalid("trailerNumbers must be non-empty and at most 30 characters each")
		}
		if !seen[t] {
			seen[t] = true
			out = append(out, t)
		}
	}
	if len(out) > 10 {
		return nil, invalid("trailerNumbers allows at most 10 trailers")
	}
	return out, nil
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
