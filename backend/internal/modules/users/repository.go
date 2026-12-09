package users

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"logistics/internal/database"
	"logistics/internal/shared/basemodel"
)

const userColumns = "id::text, code, username, email, password_hash, full_name, role, user_type, is_active, branch_code, carrier_code, phone, license_number, created_by, updated_by, created_at, updated_at"

type Repository struct {
	pool     *pgxpool.Pool
	sessions RefreshTokenRevoker
}

func NewRepository(pool *pgxpool.Pool, sessions RefreshTokenRevoker) *Repository {
	return &Repository{pool: pool, sessions: sessions}
}

func (r *Repository) Create(ctx context.Context, user User) (User, error) {
	var db interface {
		QueryRow(context.Context, string, ...any) pgx.Row
	} = r.pool
	if tx, err := database.Transaction(ctx); err == nil {
		db = tx
	}
	row := db.QueryRow(ctx, `
		INSERT INTO users (email, password_hash, full_name, role, username, user_type, carrier_code, phone, license_number,
			created_by, updated_by, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
		RETURNING `+userColumns, user.Email, user.PasswordHash, user.FullName, user.Role, user.Username,
		user.UserType, user.CarrierCode, user.Phone, user.LicenseNumber, user.CreatedBy, user.UpdatedBy, user.CreatedAt, user.UpdatedAt)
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
	if tx, err := database.Transaction(ctx); err == nil {
		return r.update(ctx, tx, code, changes)
	}
	var user User
	err := r.inTx(ctx, func(ctx context.Context) error {
		tx, err := database.Transaction(ctx)
		if err != nil {
			return err
		}
		user, err = r.update(ctx, tx, code, changes)
		return err
	})
	if err != nil {
		return User{}, fmt.Errorf("update user transaction: %w", err)
	}
	return user, nil
}

func (r *Repository) update(ctx context.Context, tx pgx.Tx, code string, changes UserChanges) (User, error) {
	var priorEmail, priorRole string
	if err := tx.QueryRow(ctx, "SELECT email, role FROM users WHERE code = $1 FOR UPDATE", code).
		Scan(&priorEmail, &priorRole); err != nil {
		return User{}, fmt.Errorf("lock user for update: %w", err)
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
				updated_at = $9,
				carrier_code = CASE WHEN $10::boolean THEN $11::text ELSE carrier_code END,
				user_type = COALESCE($12, user_type),
				phone = COALESCE($13, phone),
				license_number = COALESCE($14, license_number)
			WHERE code = $1
			RETURNING `+userColumns,
		code, changes.Email, changes.FullName, changes.Role, changes.PasswordHash, changes.IsActive,
		changes.Username, audit.UpdatedBy, audit.UpdatedAt, changes.CarrierCode.Present, changes.CarrierCode.Value,
		changes.UserType, changes.Phone, changes.LicenseNumber)
	user, err := scanUser(row)
	if err != nil {
		return User{}, err
	}
	if user.Email != priorEmail || user.Role != priorRole || changes.PasswordHash != nil ||
		(changes.IsActive != nil && !user.IsActive) {
		if err := r.sessions.RevokeUserRefreshTokens(ctx, tx, code); err != nil {
			return User{}, err
		}
	}
	return user, nil
}

func (r *Repository) inTx(ctx context.Context, run func(context.Context) error) error {
	return database.InTransaction(ctx, r.pool, run)
}

func (r *Repository) lockMutationUsers(ctx context.Context, actorCode, targetCode string) (actor, target User, err error) {
	tx, err := database.Transaction(ctx)
	if err != nil {
		return User{}, User{}, err
	}
	// Lock both accounts in code order so reciprocal updates acquire locks consistently.
	rows, err := tx.Query(ctx, "SELECT code, role, is_active FROM users WHERE code IN ($1, $2) ORDER BY code FOR UPDATE", actorCode, targetCode)
	if err != nil {
		return User{}, User{}, fmt.Errorf("lock user mutation accounts: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var user User
		if err := rows.Scan(&user.Code, &user.Role, &user.IsActive); err != nil {
			return User{}, User{}, fmt.Errorf("read locked account: %w", err)
		}
		if user.Code == actorCode {
			actor = user
		}
		if user.Code == targetCode {
			target = user
		}
	}
	return actor, target, rows.Err()
}

func (r *Repository) SetActive(ctx context.Context, code string, active bool) (User, error) {
	return r.Update(ctx, code, UserChanges{IsActive: &active})
}

func scanUser(row pgx.Row) (User, error) {
	var u User
	err := row.Scan(&u.ID, &u.Code, &u.Username, &u.Email, &u.PasswordHash, &u.FullName,
		&u.Role, &u.UserType, &u.IsActive, &u.BranchCode, &u.CarrierCode, &u.Phone, &u.LicenseNumber, &u.CreatedBy, &u.UpdatedBy, &u.CreatedAt, &u.UpdatedAt)
	if err != nil {
		return User{}, fmt.Errorf("scan user: %w", err)
	}
	u.CreatedAt = u.CreatedAt.UTC()
	u.UpdatedAt = u.UpdatedAt.UTC()
	return u, nil
}
