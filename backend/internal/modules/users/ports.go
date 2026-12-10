package users

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"logistics/internal/rbac"
	"logistics/internal/shared/codes"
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

// canHaveCarrier: vendors act for a carrier and drivers (field executives) work for one; nobody else has a carrier.
func canHaveCarrier(role, userType string) bool {
	return role == rbac.RoleVendor || role == rbac.RoleDriver || userType == TypeFieldExecutive
}

// validateCarrier enforces the carrier rule from CLAUDE.md. A vendor needs an active carrier once the carriers
// module is wired in (any checker other than PendingCarrierChecker). A driver may have one (carriers supply
// their own drivers) but does not need it. Call it inside the mutation transaction so the check and the
// write see the same data.
func (s *Service) validateCarrier(ctx context.Context, role, userType string, carrierCode *string) error {
	if !canHaveCarrier(role, userType) {
		if carrierCode != nil {
			return invalid("carrierCode", "only vendor and driver accounts can belong to a carrier")
		}
		return nil
	}
	_, pending := s.carriers.(PendingCarrierChecker)
	if carrierCode == nil {
		if pending || role != rbac.RoleVendor {
			return nil
		}
		return invalid("carrierCode", "is required for vendor accounts")
	}
	if !codes.Validate(codes.CAR, *carrierCode) {
		return invalid("carrierCode", "must be a carrier code")
	}
	active, err := s.carriers.CarrierIsActive(ctx, *carrierCode)
	if err != nil {
		return fmt.Errorf("check carrier: %w", err)
	}
	if !active {
		return invalid("carrierCode", "must be an active carrier")
	}
	return nil
}
