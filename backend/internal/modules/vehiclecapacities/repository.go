package vehiclecapacities

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"logistics/internal/database"
)

const selectCapacity = `SELECT vc.id::text, vc.code, vc.carrier_code, vc.vehicle_type_code, vc.from_date::text, vc.to_date::text,
	vc.count, vc.is_active, c.name, vt.name, vc.created_by, vc.updated_by, vc.created_at, vc.updated_at
	FROM vehicle_capacities vc
	LEFT JOIN carriers c ON c.code = vc.carrier_code
	LEFT JOIN vehicle_types vt ON vt.code = vc.vehicle_type_code`

type Repository struct{ pool *pgxpool.Pool }

func NewRepository(pool *pgxpool.Pool) *Repository { return &Repository{pool: pool} }

type dbtx interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
}

// db joins the caller's transaction when there is one.
func (r *Repository) db(ctx context.Context) dbtx {
	if tx, err := database.Transaction(ctx); err == nil {
		return tx
	}
	return r.pool
}

func (r *Repository) inTransaction(ctx context.Context, run func(context.Context) error) error {
	return database.InTransaction(ctx, r.pool, run)
}

// lock serialises writes for one carrier and vehicle type until the transaction ends, so the overlap check holds.
func (r *Repository) lock(ctx context.Context, carrierCode, vehicleTypeCode string) error {
	_, err := r.db(ctx).Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1, 0))",
		"vehicle_capacities:"+carrierCode+":"+vehicleTypeCode)
	return wrap("lock vehicle capacity", err)
}

func (r *Repository) userCarrier(ctx context.Context, userCode string) (string, error) {
	var carrier string
	err := r.db(ctx).QueryRow(ctx, "SELECT COALESCE(carrier_code, '') FROM users WHERE code = $1", userCode).Scan(&carrier)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return carrier, wrap("read user carrier", err)
}

// isActive takes the table name from the service, never from a request.
func (r *Repository) isActive(ctx context.Context, table, code string) (bool, error) {
	var ok bool
	err := r.db(ctx).QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM "+table+" WHERE code = $1 AND is_active IS TRUE)", code).Scan(&ok)
	return ok, wrap("check "+table, err)
}

func (r *Repository) overlaps(ctx context.Context, c Capacity, exceptCode string) (bool, error) {
	var ok bool
	err := r.db(ctx).QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM vehicle_capacities
		WHERE is_active IS TRUE AND carrier_code = $1 AND vehicle_type_code = $2 AND code <> $3
		AND from_date <= $5::date AND to_date >= $4::date)`,
		c.CarrierCode, c.VehicleTypeCode, exceptCode, c.FromDate, c.ToDate).Scan(&ok)
	return ok, wrap("check overlapping capacity", err)
}

func (r *Repository) list(ctx context.Context, f Filter) ([]Capacity, error) {
	rows, err := r.db(ctx).Query(ctx, selectCapacity+`
		WHERE vc.is_active IS TRUE AND ($1 = '' OR vc.carrier_code = $1) AND ($2 = '' OR vc.vehicle_type_code = $2)
		AND vc.to_date >= COALESCE(NULLIF($3, '')::date, vc.to_date)
		AND vc.from_date <= COALESCE(NULLIF($4, '')::date, vc.from_date)
		ORDER BY vc.from_date, c.name, vt.name, vc.code`, f.CarrierCode, f.VehicleTypeCode, f.From, f.To)
	if err != nil {
		return nil, fmt.Errorf("query vehicle capacities: %w", err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Capacity, error) { return scan(row) })
}

func (r *Repository) get(ctx context.Context, code string) (Capacity, error) {
	return scan(r.db(ctx).QueryRow(ctx, selectCapacity+" WHERE vc.code = $1", code))
}

func (r *Repository) insert(ctx context.Context, c Capacity) (string, error) {
	var code string
	err := r.db(ctx).QueryRow(ctx, `INSERT INTO vehicle_capacities
		(carrier_code, vehicle_type_code, from_date, to_date, count, is_active, created_by, updated_by, created_at, updated_at)
		VALUES ($1, $2, $3::date, $4::date, $5, $6, $7, $8, $9, $10) RETURNING code`,
		c.CarrierCode, c.VehicleTypeCode, c.FromDate, c.ToDate, c.Count, c.IsActive,
		c.CreatedBy, c.UpdatedBy, c.CreatedAt, c.UpdatedAt).Scan(&code)
	return code, wrap("insert vehicle capacity", err)
}

func (r *Repository) update(ctx context.Context, code string, c Capacity) error {
	_, err := r.db(ctx).Exec(ctx, `UPDATE vehicle_capacities
		SET vehicle_type_code = $2, from_date = $3::date, to_date = $4::date, count = $5, updated_by = $6, updated_at = $7
		WHERE code = $1 AND is_active IS TRUE`,
		code, c.VehicleTypeCode, c.FromDate, c.ToDate, c.Count, c.UpdatedBy, c.UpdatedAt)
	return wrap("update vehicle capacity", err)
}

func (r *Repository) deactivate(ctx context.Context, code, actor string) error {
	_, err := r.db(ctx).Exec(ctx, `UPDATE vehicle_capacities
		SET is_active = false, updated_by = NULLIF($2, ''), updated_at = statement_timestamp() WHERE code = $1`, code, actor)
	return wrap("deactivate vehicle capacity", err)
}

func scan(row pgx.Row) (Capacity, error) {
	var c Capacity
	err := row.Scan(&c.ID, &c.Code, &c.CarrierCode, &c.VehicleTypeCode, &c.FromDate, &c.ToDate, &c.Count, &c.IsActive,
		&c.CarrierName, &c.VehicleTypeName, &c.CreatedBy, &c.UpdatedBy, &c.CreatedAt, &c.UpdatedAt)
	c.CreatedAt, c.UpdatedAt = c.CreatedAt.UTC(), c.UpdatedAt.UTC()
	return c, wrap("scan vehicle capacity", err)
}

func wrap(op string, err error) error {
	if err != nil {
		return fmt.Errorf("%s: %w", op, err)
	}
	return nil
}
