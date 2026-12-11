package locations

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"logistics/internal/database"
)

const cityColumns = "id::text, code, name, state, country, is_active, created_by, updated_by, created_at, updated_at"
const branchColumns = "id::text, code, name, city_code, address_code, timezone, contact_name, contact_phone, contact_email, latitude::float8, longitude::float8, is_active, created_by, updated_by, created_at, updated_at"

type locationDB interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
}

type queries struct {
	db locationDB
}

type Repository struct {
	queries
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{queries: queries{db: pool}, pool: pool}
}

func (r *Repository) inTx(ctx context.Context, run func(context.Context, locationQueries) error) error {
	return database.InTransaction(ctx, r.pool, func(ctx context.Context) error {
		tx, err := database.Transaction(ctx)
		if err != nil {
			return err
		}
		return run(ctx, queries{db: tx})
	})
}

func (q queries) createCity(ctx context.Context, c City) (City, error) {
	return scanCity(q.db.QueryRow(ctx, `
		INSERT INTO cities (name, state, country, is_active, created_by, updated_by, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING `+cityColumns,
		c.Name, c.State, c.Country, c.IsActive, c.CreatedBy, c.UpdatedBy, c.Base.CreatedAt, c.Base.UpdatedAt))
}

func (q queries) getCity(ctx context.Context, code string, lock bool) (City, error) {
	sql := "SELECT " + cityColumns + " FROM cities WHERE code = $1"
	if lock {
		sql += " FOR UPDATE"
	}
	return scanCity(q.db.QueryRow(ctx, sql, code))
}

func (q queries) listCities(ctx context.Context) ([]City, error) {
	rows, err := q.db.Query(ctx, "SELECT "+cityColumns+" FROM cities ORDER BY code")
	if err != nil {
		return nil, fmt.Errorf("query cities: %w", err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (City, error) {
		return scanCity(row)
	})
}

func (q queries) updateCity(ctx context.Context, c City) (City, error) {
	return scanCity(q.db.QueryRow(ctx, `
		UPDATE cities SET name = $2, state = $3, country = $4, is_active = $5, updated_by = $6, updated_at = $7
		WHERE code = $1 RETURNING `+cityColumns,
		c.Code, c.Name, c.State, c.Country, c.IsActive, c.UpdatedBy, c.Base.UpdatedAt))
}

func (q queries) createBranch(ctx context.Context, b Branch) (Branch, error) {
	return scanBranch(q.db.QueryRow(ctx, `
		INSERT INTO branches (name, city_code, address_code, timezone, contact_name, contact_phone, contact_email,
			is_active, created_by, updated_by, created_at, updated_at, latitude, longitude)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, round($13::numeric, 6), round($14::numeric, 6))
		RETURNING `+branchColumns,
		b.Name, b.CityCode, b.AddressCode, b.Timezone, b.ContactName, b.ContactPhone, b.ContactEmail,
		b.IsActive, b.CreatedBy, b.UpdatedBy, b.Base.CreatedAt, b.Base.UpdatedAt, b.Latitude, b.Longitude))
}

func (q queries) getBranch(ctx context.Context, code string, lock bool) (Branch, error) {
	sql := "SELECT " + branchColumns + " FROM branches WHERE code = $1"
	if lock {
		sql += " FOR UPDATE"
	}
	return scanBranch(q.db.QueryRow(ctx, sql, code))
}

func (q queries) listBranches(ctx context.Context) ([]Branch, error) {
	rows, err := q.db.Query(ctx, "SELECT "+branchColumns+" FROM branches ORDER BY code")
	if err != nil {
		return nil, fmt.Errorf("query branches: %w", err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Branch, error) {
		return scanBranch(row)
	})
}

func (q queries) updateBranch(ctx context.Context, b Branch) (Branch, error) {
	return scanBranch(q.db.QueryRow(ctx, `
		UPDATE branches SET name = $2, city_code = $3, address_code = $4, timezone = $5, contact_name = $6,
			contact_phone = $7, contact_email = $8, is_active = $9, updated_by = $10, updated_at = $11,
			latitude = round($12::numeric, 6), longitude = round($13::numeric, 6)
		WHERE code = $1 RETURNING `+branchColumns,
		b.Code, b.Name, b.CityCode, b.AddressCode, b.Timezone, b.ContactName, b.ContactPhone, b.ContactEmail,
		b.IsActive, b.UpdatedBy, b.Base.UpdatedAt, b.Latitude, b.Longitude))
}

func scanCity(row pgx.Row) (City, error) {
	var c City
	if err := row.Scan(&c.ID, &c.Code, &c.Name, &c.State, &c.Country, &c.IsActive,
		&c.CreatedBy, &c.UpdatedBy, &c.CreatedAt, &c.UpdatedAt); err != nil {
		return City{}, fmt.Errorf("scan city: %w", err)
	}
	c.normalizeTimes()
	return c, nil
}

func scanBranch(row pgx.Row) (Branch, error) {
	var b Branch
	if err := row.Scan(&b.ID, &b.Code, &b.Name, &b.CityCode, &b.AddressCode, &b.Timezone, &b.ContactName, &b.ContactPhone, &b.ContactEmail,
		&b.Latitude, &b.Longitude, &b.IsActive, &b.CreatedBy, &b.UpdatedBy, &b.CreatedAt, &b.UpdatedAt); err != nil {
		return Branch{}, fmt.Errorf("scan branch: %w", err)
	}
	b.normalizeTimes()
	return b, nil
}
