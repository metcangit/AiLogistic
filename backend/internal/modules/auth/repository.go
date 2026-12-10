package auth

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"logistics/internal/modules/users"
	"logistics/internal/shared/basemodel"
)

type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

func (r *Repository) createRefreshSession(ctx context.Context, user users.User, session refreshSession) error {
	// Lock the matching user until the insert finishes so updates and session creation serialize.
	tag, err := r.pool.Exec(ctx, `
		INSERT INTO refresh_tokens
			(id, user_code, token_hash, family_code, expires_at, created_by, updated_by, created_at, updated_at)
		SELECT gen_random_uuid(), code, $6::text, $7::text, $8::timestamptz,
			$9::text, $10::text, $11::timestamptz, $12::timestamptz
		FROM users
		WHERE code = $1 AND email = $2 AND password_hash = $3 AND role = $4 AND username = $5 AND is_active
		FOR UPDATE`,
		user.Code, user.Email, user.PasswordHash, user.Role, user.Username, session.TokenHash, session.FamilyCode,
		session.ExpiresAt, session.CreatedBy, session.UpdatedBy, session.CreatedAt, session.UpdatedAt)
	if err != nil {
		return fmt.Errorf("insert refresh session: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("lock current user for refresh session: %w", pgx.ErrNoRows)
	}
	return nil
}

var _ users.RefreshTokenRevoker = (*Repository)(nil)

type refreshDB interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
	QueryRow(context.Context, string, ...any) pgx.Row
}

type refreshQueries struct {
	db refreshDB
}

func (r *Repository) withRefreshTransaction(ctx context.Context, run func(refreshTransaction) error) error {
	return pgx.BeginTxFunc(ctx, r.pool, pgx.TxOptions{IsoLevel: pgx.ReadCommitted}, func(tx pgx.Tx) error {
		return run(refreshQueries{db: tx})
	})
}

func (q refreshQueries) loadRefreshSession(ctx context.Context, hash string) (storedRefreshSession, error) {
	var session storedRefreshSession
	if err := q.db.QueryRow(ctx, "SELECT user_code FROM refresh_tokens WHERE token_hash = $1", hash).
		Scan(&session.User.Code); err != nil {
		return session, fmt.Errorf("find refresh session owner: %w", err)
	}
	// Lock the user before the token, in the same order as account-wide revocation.
	err := q.db.QueryRow(ctx, `
		SELECT username, email, full_name, role, user_type, branch_code, carrier_code, is_active FROM users WHERE code = $1 FOR UPDATE`, session.User.Code).
		Scan(&session.User.Username, &session.User.Email, &session.User.FullName, &session.User.Role, &session.User.UserType, &session.User.BranchCode, &session.User.CarrierCode, &session.UserActive)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return session, fmt.Errorf("lock refresh session owner: %w", err)
	}
	query := `
		SELECT family_code, expires_at, revoked_at IS NOT NULL FROM refresh_tokens
		WHERE token_hash = $1 AND user_code = $2`
	if err == nil {
		query += " FOR UPDATE"
	}
	err = q.db.QueryRow(ctx, query, hash, session.User.Code).
		Scan(&session.FamilyCode, &session.ExpiresAt, &session.Revoked)
	if err != nil {
		return session, fmt.Errorf("lock refresh session: %w", err)
	}
	return session, nil
}

func (q refreshQueries) insertRefreshSession(ctx context.Context, code string, session refreshSession) error {
	_, err := q.db.Exec(ctx, `
		INSERT INTO refresh_tokens
			(id, user_code, token_hash, family_code, expires_at, created_by, updated_by, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, $2, $3, $4, $5, $6, $7, $8)`,
		code, session.TokenHash, session.FamilyCode, session.ExpiresAt,
		session.CreatedBy, session.UpdatedBy, session.CreatedAt, session.UpdatedAt)
	if err != nil {
		return fmt.Errorf("insert rotated refresh session: %w", err)
	}
	return nil
}

func (q refreshQueries) revokeRefreshToken(ctx context.Context, hash string) error {
	// Keep the audit order when the API and database clocks differ.
	_, err := q.db.Exec(ctx, `
		UPDATE refresh_tokens AS t
		SET revoked_at = GREATEST(statement_timestamp(), created_at, updated_at),
			updated_at = GREATEST(statement_timestamp(), created_at, updated_at),
			updated_by = COALESCE(NULLIF($2, ''), (SELECT username FROM users WHERE code = t.user_code), $3)
		WHERE token_hash = $1 AND revoked_at IS NULL`, hash, basemodel.Actor(ctx), basemodel.SystemUsername)
	if err != nil {
		return fmt.Errorf("revoke refresh token: %w", err)
	}
	return nil
}

func (q refreshQueries) revokeRefreshFamily(ctx context.Context, family string) error {
	_, err := q.db.Exec(ctx, `
		UPDATE refresh_tokens AS t
		SET revoked_at = GREATEST(statement_timestamp(), created_at, updated_at),
			updated_at = GREATEST(statement_timestamp(), created_at, updated_at),
			updated_by = COALESCE(NULLIF($2, ''), (SELECT username FROM users WHERE code = t.user_code), $3)
		WHERE family_code = $1 AND revoked_at IS NULL`, family, basemodel.Actor(ctx), basemodel.SystemUsername)
	if err != nil {
		return fmt.Errorf("revoke refresh token family: %w", err)
	}
	return nil
}

func (r *Repository) RevokeUserRefreshTokens(ctx context.Context, tx pgx.Tx, code string) error {
	_, err := tx.Exec(ctx, `
		UPDATE refresh_tokens
		SET revoked_at = GREATEST(statement_timestamp(), created_at, updated_at),
			updated_at = GREATEST(statement_timestamp(), created_at, updated_at),
			updated_by = COALESCE(NULLIF($2, ''), $3)
		WHERE user_code = $1 AND revoked_at IS NULL`, code, basemodel.Actor(ctx), basemodel.SystemUsername)
	if err != nil {
		return fmt.Errorf("revoke user refresh tokens: %w", err)
	}
	return nil
}

func (r *Repository) revokeRefreshToken(ctx context.Context, hash string) error {
	return (refreshQueries{db: r.pool}).revokeRefreshToken(ctx, hash)
}

func (r *Repository) revokeAllRefreshTokens(ctx context.Context, code string) error {
	return pgx.BeginTxFunc(ctx, r.pool, pgx.TxOptions{IsoLevel: pgx.ReadCommitted}, func(tx pgx.Tx) error {
		var lockedCode string
		err := tx.QueryRow(ctx, "SELECT code FROM users WHERE code = $1 FOR UPDATE", code).Scan(&lockedCode)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("lock user for session revocation: %w", err)
		}
		return r.RevokeUserRefreshTokens(ctx, tx, code)
	})
}

func (r *Repository) DeleteExpiredRefreshTokens(ctx context.Context) (int64, error) {
	tag, err := r.pool.Exec(ctx, "DELETE FROM refresh_tokens WHERE expires_at < now() - interval '30 days'")
	if err != nil {
		return 0, fmt.Errorf("delete expired refresh tokens: %w", err)
	}
	return tag.RowsAffected(), nil
}
