package fleet

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"logistics/internal/database"
)

const (
	vehicleTypeColumns = "id::text, code, name, description, is_active, created_by, updated_by, created_at, updated_at"
	carrierColumns     = "id::text, code, name, contact_name, contact_phone, contact_email, address_code, is_active, created_by, updated_by, created_at, updated_at"
	vehicleColumns     = "id::text, code, registration_number, vehicle_type_code, carrier_code, is_active, created_by, updated_by, created_at, updated_at"
	driverColumns      = "id::text, code, name, phone, license_number, carrier_code, is_active, created_by, updated_by, created_at, updated_at"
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
		INSERT INTO carriers (name, contact_name, contact_phone, contact_email, is_active, created_by, updated_by, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9) RETURNING `+carrierColumns,
		c.Name, c.ContactName, c.ContactPhone, c.ContactEmail, c.IsActive, c.CreatedBy, c.UpdatedBy, c.CreatedAt, c.UpdatedAt))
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

// ---- carrier users ----

func (r *Repository) carrierForUser(ctx context.Context, userCode string) (Carrier, error) {
	return scanCarrier(r.db(ctx).QueryRow(ctx, "SELECT "+prefixed("c", carrierColumns)+`
		FROM carrier_users cu JOIN carriers c ON c.code = cu.carrier_code WHERE cu.user_code = $1`, userCode))
}

func (r *Repository) carrierUsers(ctx context.Context, carrierCode string) ([]CarrierUser, error) {
	rows, err := r.db(ctx).Query(ctx, `
		SELECT cu.code, cu.carrier_code, cu.user_code, u.username, u.full_name, cu.created_at
		FROM carrier_users cu LEFT JOIN users u ON u.code = cu.user_code
		WHERE cu.carrier_code = $1 ORDER BY cu.created_at, cu.code`, carrierCode)
	if err != nil {
		return nil, fmt.Errorf("query carrier users: %w", err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (CarrierUser, error) {
		var u CarrierUser
		if err := row.Scan(&u.Code, &u.CarrierCode, &u.UserCode, &u.Username, &u.FullName, &u.CreatedAt); err != nil {
			return CarrierUser{}, fmt.Errorf("scan carrier user: %w", err)
		}
		u.CreatedAt = u.CreatedAt.UTC()
		return u, nil
	})
}

// vendorUser reports the user's role and whether the account is active.
func (r *Repository) vendorUser(ctx context.Context, userCode string) (role string, active bool, err error) {
	err = r.db(ctx).QueryRow(ctx, "SELECT role, is_active FROM users WHERE code = $1", userCode).Scan(&role, &active)
	if err != nil {
		return "", false, fmt.Errorf("read user for carrier link: %w", err)
	}
	return role, active, nil
}

func (r *Repository) linkUser(ctx context.Context, carrierCode, userCode, actor string) error {
	tx, err := database.Transaction(ctx)
	if err != nil {
		return err
	}
	// Moving a vendor to another carrier replaces the link.
	if _, err := tx.Exec(ctx, `
		INSERT INTO carrier_users (carrier_code, user_code, created_by, updated_by, created_at, updated_at)
		VALUES ($1, $2, NULLIF($3, ''), NULLIF($3, ''), statement_timestamp(), statement_timestamp())
		ON CONFLICT (user_code) DO UPDATE SET carrier_code = EXCLUDED.carrier_code,
			updated_by = EXCLUDED.updated_by, updated_at = EXCLUDED.updated_at`, carrierCode, userCode, actor); err != nil {
		return fmt.Errorf("link carrier user: %w", err)
	}
	return nil
}

func (r *Repository) unlinkUser(ctx context.Context, carrierCode, userCode string) (bool, error) {
	tx, err := database.Transaction(ctx)
	if err != nil {
		return false, err
	}
	tag, err := tx.Exec(ctx, "DELETE FROM carrier_users WHERE carrier_code = $1 AND user_code = $2", carrierCode, userCode)
	if err != nil {
		return false, fmt.Errorf("unlink carrier user: %w", err)
	}
	return tag.RowsAffected() > 0, nil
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

func (r *Repository) getVehicle(ctx context.Context, code string) (Vehicle, error) {
	return scanVehicle(r.db(ctx).QueryRow(ctx, "SELECT "+vehicleColumns+" FROM vehicles WHERE code = $1", code))
}

func (r *Repository) createVehicle(ctx context.Context, v Vehicle) (Vehicle, error) {
	return scanVehicle(r.db(ctx).QueryRow(ctx, `
		INSERT INTO vehicles (registration_number, vehicle_type_code, carrier_code, is_active, created_by, updated_by, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING `+vehicleColumns,
		v.RegistrationNumber, v.VehicleTypeCode, v.CarrierCode, v.IsActive, v.CreatedBy, v.UpdatedBy, v.CreatedAt, v.UpdatedAt))
}

func (r *Repository) listDrivers(ctx context.Context, carrierCode string, activeOnly bool) ([]Driver, error) {
	rows, err := r.db(ctx).Query(ctx, "SELECT "+driverColumns+` FROM drivers
		WHERE carrier_code = $1 AND (NOT $2 OR is_active) ORDER BY name, code`, carrierCode, activeOnly)
	if err != nil {
		return nil, fmt.Errorf("query drivers: %w", err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Driver, error) { return scanDriver(row) })
}

func (r *Repository) getDriver(ctx context.Context, code string) (Driver, error) {
	return scanDriver(r.db(ctx).QueryRow(ctx, "SELECT "+driverColumns+" FROM drivers WHERE code = $1", code))
}

func (r *Repository) createDriver(ctx context.Context, d Driver) (Driver, error) {
	return scanDriver(r.db(ctx).QueryRow(ctx, `
		INSERT INTO drivers (name, phone, license_number, carrier_code, is_active, created_by, updated_by, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9) RETURNING `+driverColumns,
		d.Name, d.Phone, d.LicenseNumber, d.CarrierCode, d.IsActive, d.CreatedBy, d.UpdatedBy, d.CreatedAt, d.UpdatedAt))
}

// ---- scanning ----

func scanVehicleType(row pgx.Row) (VehicleType, error) {
	var v VehicleType
	err := row.Scan(&v.ID, &v.Code, &v.Name, &v.Description, &v.IsActive, &v.CreatedBy, &v.UpdatedBy, &v.CreatedAt, &v.UpdatedAt)
	return v, wrapScan("vehicle type", err, &v.fleetModel)
}

func scanCarrier(row pgx.Row) (Carrier, error) {
	var c Carrier
	err := row.Scan(&c.ID, &c.Code, &c.Name, &c.ContactName, &c.ContactPhone, &c.ContactEmail, &c.AddressCode, &c.IsActive,
		&c.CreatedBy, &c.UpdatedBy, &c.CreatedAt, &c.UpdatedAt)
	return c, wrapScan("carrier", err, &c.fleetModel)
}

func scanVehicle(row pgx.Row) (Vehicle, error) {
	var v Vehicle
	err := row.Scan(&v.ID, &v.Code, &v.RegistrationNumber, &v.VehicleTypeCode, &v.CarrierCode, &v.IsActive,
		&v.CreatedBy, &v.UpdatedBy, &v.CreatedAt, &v.UpdatedAt)
	return v, wrapScan("vehicle", err, &v.fleetModel)
}

func scanDriver(row pgx.Row) (Driver, error) {
	var d Driver
	err := row.Scan(&d.ID, &d.Code, &d.Name, &d.Phone, &d.LicenseNumber, &d.CarrierCode, &d.IsActive,
		&d.CreatedBy, &d.UpdatedBy, &d.CreatedAt, &d.UpdatedAt)
	return d, wrapScan("driver", err, &d.fleetModel)
}

func wrapScan(what string, err error, m *fleetModel) error {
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
