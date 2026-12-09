package users

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"logistics/internal/shared/basemodel"
)

const userColumns = "id::text, code, username, email, password_hash, full_name, role, is_active, city_code, created_by, updated_by, created_at, updated_at"

type Repository struct {
	pool     *pgxpool.Pool
	sessions RefreshTokenRevoker
}

type RefreshTokenRevoker interface {
	RevokeUserRefreshTokens(context.Context, pgx.Tx, string) error
}

func NewRepository(pool *pgxpool.Pool, sessions RefreshTokenRevoker) *Repository {
	return &Repository{pool: pool, sessions: sessions}
}

func (r *Repository) Create(ctx context.Context, user User) (User, error) {
	row := r.pool.QueryRow(ctx, `
		INSERT INTO users (email, password_hash, full_name, role, username, created_by, updated_by, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING `+userColumns, user.Email, user.PasswordHash, user.FullName, user.Role, user.Username,
		user.CreatedBy, user.UpdatedBy, user.CreatedAt, user.UpdatedAt)
	return scanUser(row)
}

func (r *Repository) GetByCode(ctx context.Context, code string) (User, error) {
	return scanUser(r.pool.QueryRow(ctx, "SELECT "+userColumns+" FROM users WHERE code = $1", code))
}

func (r *Repository) GetByEmail(ctx context.Context, email string) (User, error) {
	return scanUser(r.pool.QueryRow(ctx, "SELECT "+userColumns+" FROM users WHERE email = $1", email))
}

func (r *Repository) List(ctx context.Context, limit, offset int) (UserPage, error) {
	page := UserPage{Users: []User{}, Limit: limit, Offset: offset}
	err := pgx.BeginTxFunc(ctx, r.pool, pgx.TxOptions{
		IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly,
	}, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM users").Scan(&page.Total); err != nil {
			return fmt.Errorf("count users: %w", err)
		}
		rows, err := tx.Query(ctx, "SELECT "+userColumns+
			" FROM users ORDER BY created_at DESC, code DESC LIMIT $1 OFFSET $2", limit, offset)
		if err != nil {
			return fmt.Errorf("query users: %w", err)
		}
		defer rows.Close()
		for rows.Next() {
			user, err := scanUser(rows)
			if err != nil {
				return err
			}
			page.Users = append(page.Users, user)
		}
		return rows.Err()
	})
	if err != nil {
		return UserPage{}, fmt.Errorf("list users: %w", err)
	}
	return page, nil
}

func (r *Repository) Update(ctx context.Context, code string, changes UserChanges) (User, error) {
	var user User
	err := pgx.BeginTxFunc(ctx, r.pool, pgx.TxOptions{IsoLevel: pgx.ReadCommitted}, func(tx pgx.Tx) error {
		// Start the update statement after any login holding the same lock has committed.
		var priorEmail, priorRole string
		if err := tx.QueryRow(ctx, "SELECT email, role FROM users WHERE code = $1 FOR UPDATE", code).
			Scan(&priorEmail, &priorRole); err != nil {
			return fmt.Errorf("lock user for update: %w", err)
		}
		var audit basemodel.Base
		audit.Touch(basemodel.Actor(ctx))
		row := tx.QueryRow(ctx, `
		UPDATE users SET
				email = COALESCE($2, email),
				full_name = COALESCE($3, full_name),
				role = COALESCE($4, role),
				password_hash = COALESCE($5, password_hash),
				is_active = COALESCE($6, is_active),
				username = COALESCE($7, username),
				updated_by = $8,
				updated_at = $9
			WHERE code = $1
			RETURNING `+userColumns,
			code, changes.Email, changes.FullName, changes.Role, changes.PasswordHash, changes.IsActive,
			changes.Username, audit.UpdatedBy, audit.UpdatedAt)
		var err error
		user, err = scanUser(row)
		if err != nil {
			return err
		}
		if user.Email != priorEmail || user.Role != priorRole || changes.PasswordHash != nil ||
			(changes.IsActive != nil && !user.IsActive) {
			return r.sessions.RevokeUserRefreshTokens(ctx, tx, code)
		}
		return nil
	})
	if err != nil {
		return User{}, fmt.Errorf("update user transaction: %w", err)
	}
	return user, nil
}

func (r *Repository) SetActive(ctx context.Context, code string, active bool) (User, error) {
	return r.Update(ctx, code, UserChanges{IsActive: &active})
}

func scanUser(row pgx.Row) (User, error) {
	var u User
	err := row.Scan(&u.ID, &u.Code, &u.Username, &u.Email, &u.PasswordHash, &u.FullName,
		&u.Role, &u.IsActive, &u.CityCode, &u.CreatedBy, &u.UpdatedBy, &u.CreatedAt, &u.UpdatedAt)
	if err != nil {
		return User{}, fmt.Errorf("scan user: %w", err)
	}
	u.CreatedAt = u.CreatedAt.UTC()
	u.UpdatedAt = u.UpdatedAt.UTC()
	return u, nil
}
