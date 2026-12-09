package userbranches

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"logistics/internal/database"
	"logistics/internal/shared/basemodel"
)

type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

func (r *Repository) inTx(ctx context.Context, run func(context.Context) error) error {
	return database.InTransaction(ctx, r.pool, run)
}

func (r *Repository) inReadSnapshot(ctx context.Context, run func(context.Context) error) error {
	return database.InReadSnapshot(ctx, r.pool, run)
}

type assignmentQueryer interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}

func (r *Repository) list(ctx context.Context, userCode string) ([]Assignment, error) {
	var db assignmentQueryer = r.pool
	if tx, err := database.Transaction(ctx); err == nil {
		db = tx
	}
	rows, err := db.Query(ctx, `
		SELECT code, user_code, branch_code, is_default FROM user_branches
		WHERE user_code = $1 ORDER BY created_at NULLS LAST, code`, userCode)
	if err != nil {
		return nil, fmt.Errorf("query branch assignments: %w", err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Assignment, error) {
		var a Assignment
		err := row.Scan(&a.Code, &a.UserCode, &a.BranchCode, &a.IsDefault)
		return a, err
	})
}

func (r *Repository) insert(ctx context.Context, a Assignment) (Assignment, error) {
	tx, err := database.Transaction(ctx)
	if err != nil {
		return Assignment{}, err
	}
	err = tx.QueryRow(ctx, `
		INSERT INTO user_branches (user_code, branch_code, is_default, created_by, updated_by, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING code, created_at, updated_at`,
		a.UserCode, a.BranchCode, a.IsDefault, a.CreatedBy, a.UpdatedBy, a.CreatedAt, a.UpdatedAt).
		Scan(&a.Code, &a.CreatedAt, &a.UpdatedAt)
	if err != nil {
		return Assignment{}, fmt.Errorf("insert branch assignment: %w", err)
	}
	a.CreatedAt = a.CreatedAt.UTC()
	a.UpdatedAt = a.UpdatedAt.UTC()
	return a, nil
}

func (r *Repository) clearOtherDefault(ctx context.Context, userCode, branchCode string) error {
	tx, err := database.Transaction(ctx)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
		UPDATE user_branches SET is_default = false, updated_by = NULLIF($3, ''), updated_at = statement_timestamp()
		WHERE user_code = $1 AND branch_code <> $2 AND is_default`, userCode, branchCode, basemodel.Actor(ctx))
	if err != nil {
		return fmt.Errorf("clear previous default: %w", err)
	}
	return nil
}

func (r *Repository) setDefault(ctx context.Context, userCode, branchCode string) error {
	tx, err := database.Transaction(ctx)
	if err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `
		UPDATE user_branches SET is_default = true, updated_by = NULLIF($3, ''), updated_at = statement_timestamp()
		WHERE user_code = $1 AND branch_code = $2`, userCode, branchCode, basemodel.Actor(ctx))
	if err != nil {
		return fmt.Errorf("set default assignment: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}

func (r *Repository) remove(ctx context.Context, userCode, branchCode string) (bool, error) {
	tx, err := database.Transaction(ctx)
	if err != nil {
		return false, err
	}
	var wasDefault bool
	err = tx.QueryRow(ctx, `
		DELETE FROM user_branches WHERE user_code = $1 AND branch_code = $2 RETURNING is_default`,
		userCode, branchCode).Scan(&wasDefault)
	if err != nil {
		return false, fmt.Errorf("delete branch assignment: %w", err)
	}
	return wasDefault, nil
}

func (r *Repository) shareBranch(ctx context.Context, actorCode, targetCode string) (bool, error) {
	tx, err := database.Transaction(ctx)
	if err != nil {
		return false, err
	}
	var shared bool
	err = tx.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT FROM user_branches AS actor
			JOIN user_branches AS target USING (branch_code)
			WHERE actor.user_code = $1 AND target.user_code = $2
		)`, actorCode, targetCode).Scan(&shared)
	if err != nil {
		return false, fmt.Errorf("check shared branch assignments: %w", err)
	}
	return shared, nil
}
