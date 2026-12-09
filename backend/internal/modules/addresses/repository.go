package addresses

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"logistics/internal/database"
)

const columns = "id::text, code, line1, line2, landmark, city_code, pincode, latitude, longitude, is_active, created_by, updated_by, created_at, updated_at"

type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

func (r *Repository) inTx(ctx context.Context, run func(context.Context) error) error {
	return database.InTransaction(ctx, r.pool, run)
}

func (r *Repository) create(ctx context.Context, a Address) (Address, error) {
	tx, err := database.Transaction(ctx)
	if err != nil {
		return Address{}, err
	}
	return scan(tx.QueryRow(ctx, `
		INSERT INTO addresses (line1, line2, landmark, city_code, pincode, latitude, longitude,
			is_active, created_by, updated_by, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
		RETURNING `+columns, a.Line1, a.Line2, a.Landmark, a.CityCode, a.Pincode, a.Latitude, a.Longitude,
		a.IsActive, a.CreatedBy, a.UpdatedBy, a.Base.CreatedAt, a.Base.UpdatedAt))
}

func (r *Repository) get(ctx context.Context, code string) (Address, error) {
	return scan(r.pool.QueryRow(ctx, "SELECT "+columns+" FROM addresses WHERE code = $1", code))
}

func (r *Repository) lock(ctx context.Context, code string) (Address, error) {
	tx, err := database.Transaction(ctx)
	if err != nil {
		return Address{}, err
	}
	return scan(tx.QueryRow(ctx, "SELECT "+columns+" FROM addresses WHERE code = $1 FOR UPDATE", code))
}

func (r *Repository) list(ctx context.Context) ([]Address, error) {
	rows, err := r.pool.Query(ctx, "SELECT "+columns+" FROM addresses ORDER BY code")
	if err != nil {
		return nil, fmt.Errorf("list addresses: %w", err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Address, error) { return scan(row) })
}

func (r *Repository) update(ctx context.Context, a Address) (Address, error) {
	tx, err := database.Transaction(ctx)
	if err != nil {
		return Address{}, err
	}
	return scan(tx.QueryRow(ctx, `
		UPDATE addresses SET line1 = $2, line2 = $3, landmark = $4, city_code = $5,
			pincode = $6, latitude = $7, longitude = $8, is_active = $9, updated_by = $10, updated_at = $11
		WHERE code = $1 RETURNING `+columns, a.Code, a.Line1, a.Line2, a.Landmark, a.CityCode,
		a.Pincode, a.Latitude, a.Longitude, a.IsActive, a.UpdatedBy, a.Base.UpdatedAt))
}

func (r *Repository) hasBranchInDifferentCity(ctx context.Context, addressCode, cityCode string) (bool, error) {
	tx, err := database.Transaction(ctx)
	if err != nil {
		return false, err
	}
	var exists bool
	err = tx.QueryRow(ctx, `SELECT EXISTS (
		SELECT 1 FROM branches WHERE address_code = $1 AND city_code IS DISTINCT FROM $2
	)`, addressCode, cityCode).Scan(&exists)
	return exists, err
}

func scan(row pgx.Row) (Address, error) {
	var a Address
	if err := row.Scan(&a.ID, &a.Code, &a.Line1, &a.Line2, &a.Landmark, &a.CityCode, &a.Pincode,
		&a.Latitude, &a.Longitude, &a.IsActive, &a.CreatedBy, &a.UpdatedBy, &a.CreatedAt, &a.UpdatedAt); err != nil {
		return Address{}, fmt.Errorf("scan address: %w", err)
	}
	if a.CreatedAt != nil {
		a.Base.CreatedAt = a.CreatedAt.UTC()
		a.CreatedAt = &a.Base.CreatedAt
	}
	if a.UpdatedAt != nil {
		a.Base.UpdatedAt = a.UpdatedAt.UTC()
		a.UpdatedAt = &a.Base.UpdatedAt
	}
	return a, nil
}
