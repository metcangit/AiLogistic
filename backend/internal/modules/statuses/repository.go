package statuses

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"logistics/internal/database"
)

const columns = "id::text, code, name, description, type, is_active, created_by, updated_by, created_at, updated_at"

type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

func (r *Repository) inTx(ctx context.Context, run func(context.Context) error) error {
	return database.InTransaction(ctx, r.pool, run)
}

func (r *Repository) create(ctx context.Context, status Status) (Status, error) {
	return scan(r.pool.QueryRow(ctx, `
		INSERT INTO statuses (name, description, type, is_active, created_by, updated_by, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING `+columns, status.Name, status.Description, status.Type, status.IsActive,
		status.CreatedBy, status.UpdatedBy, status.Base.CreatedAt, status.Base.UpdatedAt))
}

func (r *Repository) list(ctx context.Context, statusType *string) ([]Status, error) {
	rows, err := r.pool.Query(ctx, "SELECT "+columns+`
		FROM statuses
		WHERE ($1::text IS NULL OR type = $1)
		ORDER BY type, lower(name), code`, statusType)
	if err != nil {
		return nil, fmt.Errorf("list statuses: %w", err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Status, error) { return scan(row) })
}

func (r *Repository) get(ctx context.Context, code string) (Status, error) {
	return scan(r.pool.QueryRow(ctx, "SELECT "+columns+" FROM statuses WHERE code = $1", code))
}

func (r *Repository) lock(ctx context.Context, code string) (Status, error) {
	tx, err := database.Transaction(ctx)
	if err != nil {
		return Status{}, err
	}
	return scan(tx.QueryRow(ctx, "SELECT "+columns+" FROM statuses WHERE code = $1 FOR UPDATE", code))
}

func (r *Repository) update(ctx context.Context, status Status) (Status, error) {
	tx, err := database.Transaction(ctx)
	if err != nil {
		return Status{}, err
	}
	return scan(tx.QueryRow(ctx, `
		UPDATE statuses SET name = $2, description = $3, type = $4, is_active = $5,
			updated_by = $6, updated_at = $7
		WHERE code = $1 RETURNING `+columns, status.Code, status.Name, status.Description,
		status.Type, status.IsActive, status.UpdatedBy, status.Base.UpdatedAt))
}

func (r *Repository) resolveCode(ctx context.Context, statusType, name, cachedCode string) (string, error) {
	var db interface {
		QueryRow(context.Context, string, ...any) pgx.Row
	} = r.pool
	query := "SELECT code FROM statuses WHERE type = $1 AND lower(name) = lower($2) AND is_active IS TRUE"
	args := []any{statusType, name}
	if cachedCode != "" {
		query += " AND code = $3"
		args = append(args, cachedCode)
	}
	if tx, err := database.Transaction(ctx); err == nil {
		db = tx
		query += " FOR SHARE"
	}
	var code string
	err := db.QueryRow(ctx, query, args...).Scan(&code)
	return code, err
}

func scan(row pgx.Row) (Status, error) {
	var status Status
	err := row.Scan(&status.ID, &status.Code, &status.Name, &status.Description, &status.Type,
		&status.IsActive, &status.CreatedBy, &status.UpdatedBy, &status.CreatedAt, &status.UpdatedAt)
	if err != nil {
		return Status{}, fmt.Errorf("scan status: %w", err)
	}
	if status.CreatedAt != nil {
		status.Base.CreatedAt = status.CreatedAt.UTC()
		status.CreatedAt = &status.Base.CreatedAt
	}
	if status.UpdatedAt != nil {
		status.Base.UpdatedAt = status.UpdatedAt.UTC()
		status.UpdatedAt = &status.Base.UpdatedAt
	}
	return status, nil
}
