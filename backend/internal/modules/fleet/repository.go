package fleet

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"logistics/internal/database"
	"logistics/internal/shared/basemodel"
)

const (
	vehicleTypeColumns = "id::text, code, name, description, is_active, created_by, updated_by, created_at, updated_at"
	carrierColumns     = "id::text, code, name, contact_name, contact_phone, contact_email, backup_email, address_code, vehicle_type_codes, branch_codes, is_active, created_by, updated_by, created_at, updated_at"
	vehicleColumns     = "id::text, code, registration_number, vehicle_type_code, carrier_code, length::float8, breadth::float8, capacity::float8, trailer_numbers, is_active, created_by, updated_by, created_at, updated_at"
	executiveColumns   = "id::text, code, username, email, full_name, phone, license_number, carrier_code, is_active, created_by, updated_by, created_at, updated_at"
)

type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

// db uses the caller's transaction when there is one, so other modules can read inside their own locks.
func (r *Repository) db(ctx context.Context) interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
} {
	if tx, err := database.Transaction(ctx); err == nil {
		return tx
	}
	return r.pool
}

func (r *Repository) inTx(ctx context.Context, run func(context.Context) error) error {
	if _, err := database.Transaction(ctx); err == nil {
		return run(ctx)
	}
	return database.InTransaction(ctx, r.pool, run)
}

// ---- vehicle types ----

func (r *Repository) listVehicleTypes(ctx context.Context) ([]VehicleType, error) {
	rows, err := r.db(ctx).Query(ctx, "SELECT "+vehicleTypeColumns+" FROM vehicle_types ORDER BY name, code")
	if err != nil {
		return nil, fmt.Errorf("query vehicle types: %w", err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (VehicleType, error) { return scanVehicleType(row) })
}

func (r *Repository) getVehicleType(ctx context.Context, code string) (VehicleType, error) {
	return scanVehicleType(r.db(ctx).QueryRow(ctx, "SELECT "+vehicleTypeColumns+" FROM vehicle_types WHERE code = $1", code))
}

func (r *Repository) createVehicleType(ctx context.Context, v VehicleType) (VehicleType, error) {
	return scanVehicleType(r.db(ctx).QueryRow(ctx, `
		INSERT INTO vehicle_types (name, description, is_active, created_by, updated_by, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING `+vehicleTypeColumns,
		v.Name, v.Description, v.IsActive, v.CreatedBy, v.UpdatedBy, v.CreatedAt, v.UpdatedAt))
}

// ---- carriers ----

func (r *Repository) listCarriers(ctx context.Context) ([]Carrier, error) {
	rows, err := r.db(ctx).Query(ctx, "SELECT "+carrierColumns+" FROM carriers ORDER BY name, code")
	if err != nil {
		return nil, fmt.Errorf("query carriers: %w", err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Carrier, error) { return scanCarrier(row) })
}

func (r *Repository) getCarrier(ctx context.Context, code string) (Carrier, error) {
	return scanCarrier(r.db(ctx).QueryRow(ctx, "SELECT "+carrierColumns+" FROM carriers WHERE code = $1", code))
}

func (r *Repository) createCarrier(ctx context.Context, c Carrier) (Carrier, error) {
	return scanCarrier(r.db(ctx).QueryRow(ctx, `
		INSERT INTO carriers (name, contact_name, contact_phone, contact_email, backup_email, vehicle_type_codes, branch_codes,
			is_active, created_by, updated_by, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12) RETURNING `+carrierColumns,
		c.Name, c.ContactName, c.ContactPhone, c.ContactEmail, c.BackupEmail, nonNil(c.VehicleTypeCodes), nonNil(c.BranchCodes),
		c.IsActive, c.CreatedBy, c.UpdatedBy, c.CreatedAt, c.UpdatedAt))
}

// eligibleCarriers returns active carriers that own at least one active vehicle of the type.
func (r *Repository) eligibleCarriers(ctx context.Context, vehicleTypeCode string) ([]Carrier, error) {
	rows, err := r.db(ctx).Query(ctx, "SELECT "+prefixed("c", carrierColumns)+` FROM carriers c
		WHERE c.is_active AND EXISTS (
			SELECT 1 FROM vehicles v WHERE v.carrier_code = c.code AND v.vehicle_type_code = $1 AND v.is_active)
		ORDER BY c.name, c.code`, vehicleTypeCode)
	if err != nil {
		return nil, fmt.Errorf("query eligible carriers: %w", err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Carrier, error) { return scanCarrier(row) })
}

// ---- vendor accounts (users.carrier_code) ----

func (r *Repository) carrierForUser(ctx context.Context, userCode string) (Carrier, error) {
	return scanCarrier(r.db(ctx).QueryRow(ctx, "SELECT "+prefixed("c", carrierColumns)+`
		FROM users u JOIN carriers c ON c.code = u.carrier_code WHERE u.code = $1 AND u.role = 'vendor'`, userCode))
}

// carrierActive locks the carrier row for the caller's transaction, when there is one.
func (r *Repository) carrierActive(ctx context.Context, code string) (bool, error) {
	query := "SELECT COALESCE(is_active, false) FROM carriers WHERE code = $1"
	if _, err := database.Transaction(ctx); err == nil {
		query += " FOR SHARE"
	}
	var active bool
	err := r.db(ctx).QueryRow(ctx, query, code).Scan(&active)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("read carrier: %w", err)
	}
	return active, nil
}

// linkableUser reports the user's role and type and whether the account is active.
func (r *Repository) linkableUser(ctx context.Context, userCode string) (role string, userType *string, active bool, err error) {
	err = r.db(ctx).QueryRow(ctx, "SELECT role, user_type, is_active FROM users WHERE code = $1", userCode).Scan(&role, &userType, &active)
	if err != nil {
		return "", nil, false, fmt.Errorf("read user for carrier link: %w", err)
	}
	return role, userType, active, nil
}

func (r *Repository) linkUser(ctx context.Context, carrierCode, userCode, actor string) error {
	tx, err := database.Transaction(ctx)
	if err != nil {
		return err
	}
	// Linking moves the vendor to this carrier; a vendor always belongs to exactly one.
	if _, err := tx.Exec(ctx, `UPDATE users SET carrier_code = $1, updated_by = NULLIF($3, ''), updated_at = statement_timestamp()
		WHERE code = $2`, carrierCode, userCode, actor); err != nil {
		return fmt.Errorf("link carrier user: %w", err)
	}
	return nil
}

// ---- vehicles and drivers ----

func (r *Repository) listVehicles(ctx context.Context, carrierCode, vehicleTypeCode string, activeOnly bool) ([]Vehicle, error) {
	rows, err := r.db(ctx).Query(ctx, "SELECT "+vehicleColumns+` FROM vehicles
		WHERE carrier_code = $1 AND ($2 = '' OR vehicle_type_code = $2) AND (NOT $3 OR is_active)
		ORDER BY registration_number, code`, carrierCode, vehicleTypeCode, activeOnly)
	if err != nil {
		return nil, fmt.Errorf("query vehicles: %w", err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Vehicle, error) { return scanVehicle(row) })
}

func (r *Repository) listAllVehicles(ctx context.Context) ([]Vehicle, error) {
	rows, err := r.db(ctx).Query(ctx, "SELECT "+vehicleColumns+" FROM vehicles ORDER BY registration_number, code")
	if err != nil {
		return nil, fmt.Errorf("query all vehicles: %w", err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Vehicle, error) { return scanVehicle(row) })
}

func (r *Repository) getVehicle(ctx context.Context, code string) (Vehicle, error) {
	return scanVehicle(r.db(ctx).QueryRow(ctx, "SELECT "+vehicleColumns+" FROM vehicles WHERE code = $1", code))
}

func (r *Repository) findVehicleByRegistration(ctx context.Context, registration string) (Vehicle, error) {
	return scanVehicle(r.db(ctx).QueryRow(ctx, "SELECT "+vehicleColumns+` FROM vehicles
		WHERE upper(regexp_replace(registration_number, '\s', '', 'g')) = upper(regexp_replace($1, '\s', '', 'g'))
		ORDER BY code LIMIT 1 FOR SHARE`, registration))
}

func (r *Repository) createVehicle(ctx context.Context, v Vehicle) (Vehicle, error) {
	return scanVehicle(r.db(ctx).QueryRow(ctx, `
		INSERT INTO vehicles (registration_number, vehicle_type_code, carrier_code, length, breadth, capacity, trailer_numbers,
			is_active, created_by, updated_by, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12) RETURNING `+vehicleColumns,
		v.RegistrationNumber, v.VehicleTypeCode, v.CarrierCode, v.Length, v.Breadth, v.Capacity, nonNil(v.TrailerNumbers),
		v.IsActive, v.CreatedBy, v.UpdatedBy, v.CreatedAt, v.UpdatedAt))
}

// column is one "column = value" of an UPDATE.
type column struct {
	name  string
	value any
}

// updateByCode updates the row with the given code and returns it scanned with scan; updated_by and updated_at are set too.
func updateByCode[T any](ctx context.Context, r *Repository, table, returning, code string, cols []column, actor string, scan func(pgx.Row) (T, error)) (T, error) {
	sets := make([]string, 0, len(cols)+2)
	args := []any{code}
	for _, c := range cols {
		args = append(args, c.value)
		sets = append(sets, fmt.Sprintf("%s = $%d", c.name, len(args)))
	}
	args = append(args, actor)
	sets = append(sets, fmt.Sprintf("updated_by = $%d", len(args)), "updated_at = now()")
	return scan(r.db(ctx).QueryRow(ctx, "UPDATE "+table+" SET "+strings.Join(sets, ", ")+" WHERE code = $1 RETURNING "+returning, args...))
}

func (r *Repository) updateCarrier(ctx context.Context, code string, cols []column, actor string) (Carrier, error) {
	return updateByCode(ctx, r, "carriers", carrierColumns, code, cols, actor, scanCarrier)
}

func (r *Repository) updateVehicleType(ctx context.Context, code string, cols []column, actor string) (VehicleType, error) {
	return updateByCode(ctx, r, "vehicle_types", vehicleTypeColumns, code, cols, actor, scanVehicleType)
}

func (r *Repository) updateVehicle(ctx context.Context, code string, cols []column, actor string) (Vehicle, error) {
	return updateByCode(ctx, r, "vehicles", vehicleColumns, code, cols, actor, scanVehicle)
}

// addCarrierVehicleType adds a vehicle type to the carrier's list if it is missing, so a carrier that adds a
// vehicle of a new type also gets bids for that type. An empty list means no limit and stays empty: adding
// the type there would limit the carrier to that one type.
func (r *Repository) addCarrierVehicleType(ctx context.Context, carrierCode, vehicleTypeCode, actor string) error {
	rows, err := r.db(ctx).Query(ctx, `UPDATE carriers SET vehicle_type_codes = array_append(COALESCE(vehicle_type_codes, '{}'), $2::text),
		updated_by = $3, updated_at = now()
		WHERE code = $1 AND cardinality(COALESCE(vehicle_type_codes, '{}')) > 0
		AND NOT ($2::text = ANY(COALESCE(vehicle_type_codes, '{}')))`, carrierCode, vehicleTypeCode, actor)
	if err != nil {
		return fmt.Errorf("add carrier vehicle type: %w", err)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return fmt.Errorf("add carrier vehicle type: %w", err)
	}
	return nil
}

// listFieldExecutives returns the carrier's field executives (users with user_type FIELD_EXECUTIVE).
func (r *Repository) listFieldExecutives(ctx context.Context, carrierCode string, activeOnly bool) ([]FieldExecutive, error) {
	rows, err := r.db(ctx).Query(ctx, "SELECT "+executiveColumns+` FROM users
		WHERE carrier_code = $1 AND user_type = 'FIELD_EXECUTIVE' AND (NOT $2 OR is_active) ORDER BY full_name, code`, carrierCode, activeOnly)
	if err != nil {
		return nil, fmt.Errorf("query field executives: %w", err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (FieldExecutive, error) { return scanExecutive(row) })
}

func (r *Repository) vendorAccounts(ctx context.Context, carrierCode string) ([]VendorAccount, error) {
	rows, err := r.db(ctx).Query(ctx, `SELECT code, username, full_name FROM users
		WHERE carrier_code = $1 AND role = 'vendor' ORDER BY created_at, code`, carrierCode)
	if err != nil {
		return nil, fmt.Errorf("query vendor accounts: %w", err)
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[VendorAccount])
}

func (r *Repository) getFieldExecutive(ctx context.Context, code string) (FieldExecutive, error) {
	return scanExecutive(r.db(ctx).QueryRow(ctx, "SELECT "+executiveColumns+" FROM users WHERE code = $1 AND user_type = 'FIELD_EXECUTIVE'", code))
}

// activeVehicleTypes counts how many of the codes are active vehicle types.
func (r *Repository) activeVehicleTypes(ctx context.Context, codes []string) (int, error) {
	var n int
	err := r.db(ctx).QueryRow(ctx, "SELECT count(*) FROM vehicle_types WHERE code = ANY($1) AND is_active IS NOT FALSE", codes).Scan(&n)
	return n, wrapQuery("count vehicle types", err)
}

// activeBranches counts how many of the codes are active branches.
func (r *Repository) activeBranches(ctx context.Context, codes []string) (int, error) {
	var n int
	err := r.db(ctx).QueryRow(ctx, "SELECT count(*) FROM branches WHERE code = ANY($1) AND is_active IS NOT FALSE", codes).Scan(&n)
	return n, wrapQuery("count branches", err)
}

func wrapQuery(op string, err error) error {
	if err != nil {
		return fmt.Errorf("%s: %w", op, err)
	}
	return nil
}

func nonNil(v []string) []string {
	if v == nil {
		return []string{}
	}
	return v
}

// ---- scanning ----

func scanVehicleType(row pgx.Row) (VehicleType, error) {
	var v VehicleType
	err := row.Scan(&v.ID, &v.Code, &v.Name, &v.Description, &v.IsActive, &v.CreatedBy, &v.UpdatedBy, &v.CreatedAt, &v.UpdatedAt)
	return v, wrapScan("vehicle type", err, &v.Model)
}

func scanCarrier(row pgx.Row) (Carrier, error) {
	var c Carrier
	err := row.Scan(&c.ID, &c.Code, &c.Name, &c.ContactName, &c.ContactPhone, &c.ContactEmail, &c.BackupEmail, &c.AddressCode,
		&c.VehicleTypeCodes, &c.BranchCodes, &c.IsActive, &c.CreatedBy, &c.UpdatedBy, &c.CreatedAt, &c.UpdatedAt)
	c.VehicleTypeCodes, c.BranchCodes = nonNil(c.VehicleTypeCodes), nonNil(c.BranchCodes)
	return c, wrapScan("carrier", err, &c.Model)
}

func scanVehicle(row pgx.Row) (Vehicle, error) {
	var v Vehicle
	err := row.Scan(&v.ID, &v.Code, &v.RegistrationNumber, &v.VehicleTypeCode, &v.CarrierCode, &v.Length, &v.Breadth, &v.Capacity,
		&v.TrailerNumbers, &v.IsActive, &v.CreatedBy, &v.UpdatedBy, &v.CreatedAt, &v.UpdatedAt)
	v.TrailerNumbers = nonNil(v.TrailerNumbers)
	return v, wrapScan("vehicle", err, &v.Model)
}

func scanExecutive(row pgx.Row) (FieldExecutive, error) {
	var e FieldExecutive
	err := row.Scan(&e.ID, &e.Code, &e.Username, &e.Email, &e.Name, &e.Phone, &e.LicenseNumber, &e.CarrierCode, &e.IsActive,
		&e.CreatedBy, &e.UpdatedBy, &e.CreatedAt, &e.UpdatedAt)
	return e, wrapScan("field executive", err, &e.Model)
}

func wrapScan(what string, err error, m *basemodel.Model) error {
	if err != nil {
		return fmt.Errorf("scan %s: %w", what, err)
	}
	m.CreatedAt, m.UpdatedAt = m.CreatedAt.UTC(), m.UpdatedAt.UTC()
	return nil
}

func prefixed(alias, columns string) string {
	out := ""
	for i, c := range splitColumns(columns) {
		if i > 0 {
			out += ", "
		}
		if c == "id::text" {
			out += alias + ".id::text"
		} else {
			out += alias + "." + c
		}
	}
	return out
}

func splitColumns(columns string) []string {
	var parts []string
	start := 0
	for i := 0; i <= len(columns); i++ {
		if i == len(columns) || columns[i] == ',' {
			part := columns[start:i]
			for len(part) > 0 && part[0] == ' ' {
				part = part[1:]
			}
			parts = append(parts, part)
			start = i + 1
		}
	}
	return parts
}
