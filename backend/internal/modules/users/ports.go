package users

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// RefreshTokenRevoker revokes sessions using the transaction that updated the user.
type RefreshTokenRevoker interface {
	RevokeUserRefreshTokens(context.Context, pgx.Tx, string) error
}
