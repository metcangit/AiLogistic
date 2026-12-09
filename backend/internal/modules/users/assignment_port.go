package users

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"logistics/internal/database"
	"logistics/internal/rbac"
	"logistics/internal/shared/basemodel"
	"logistics/internal/shared/codes"
	apperrors "logistics/internal/shared/errors"
)

func (s *Service) AuthorizeBranchAssignment(ctx context.Context, code string, shares func(context.Context, string, string) (bool, error)) (bool, error) {
	actor, target, err := s.authorizeUserMutation(ctx, code, rbac.UsersUpdate)
	if err != nil {
		return false, err
	}
	if actor.Role != rbac.RoleAdmin {
		shared, err := shares(ctx, actor.Code, target.Code)
		if err != nil {
			return false, err
		}
		if !shared {
			return false, apperrors.ErrForbidden
		}
	}
	return target.IsActive, nil
}

// SetHomeBranch keeps users.branch_code equal to the user's default branch (a nil code clears it).
// It runs in the branch-assignment transaction, so the two tables never disagree.
func (s *Service) SetHomeBranch(ctx context.Context, userCode string, branchCode *string) error {
	if err := validateCode(userCode); err != nil {
		return err
	}
	if branchCode != nil && !codes.Validate(codes.BRN, *branchCode) {
		return invalid("branchCode", "must be a branch code")
	}
	return mapRepositoryError("set home branch", s.repo.setHomeBranch(ctx, userCode, branchCode))
}

func (r *Repository) setHomeBranch(ctx context.Context, userCode string, branchCode *string) error {
	tx, err := database.Transaction(ctx)
	if err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `
		UPDATE users SET branch_code = $2, updated_by = NULLIF($3, ''), updated_at = statement_timestamp()
		WHERE code = $1`, userCode, branchCode, basemodel.Actor(ctx))
	if err != nil {
		return fmt.Errorf("write home branch: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}
