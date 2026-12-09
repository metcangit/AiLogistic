package users

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// RefreshTokenRevoker revokes sessions using the transaction that updated the user.
type RefreshTokenRevoker interface {
	RevokeUserRefreshTokens(context.Context, pgx.Tx, string) error
}

// CarrierChecker verifies a carrier in the user's mutation transaction.
type CarrierChecker interface {
	CarrierIsActive(context.Context, string) (bool, error)
}

// PendingCarrierChecker rejects carrier assignments until the carriers module is available.
type PendingCarrierChecker struct{}

func (PendingCarrierChecker) CarrierIsActive(context.Context, string) (bool, error) {
	return false, nil
}
