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

func (s *Service) AuthorizeCityAssignment(ctx context.Context, code string) (bool, error) {
	_, target, err := s.authorizeUserMutation(ctx, code, rbac.UsersUpdate)
	return target.IsActive, err
}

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

func (s *Service) SetAssignedCity(ctx context.Context, userCode, cityCode string) error {
	if err := validateCode(userCode); err != nil {
		return err
	}
	if !codes.Validate(codes.CTY, cityCode) {
		return invalid("cityCode", "must be a city code")
	}
	if _, _, err := s.authorizeUserMutation(ctx, userCode, rbac.UsersUpdate); err != nil {
		return err
	}
	return mapRepositoryError("set assigned city", s.repo.setAssignedCity(ctx, userCode, cityCode))
}

func (r *Repository) setAssignedCity(ctx context.Context, userCode, cityCode string) error {
	tx, err := database.Transaction(ctx)
	if err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `
		UPDATE users SET city_code = $2, updated_by = NULLIF($3, ''), updated_at = statement_timestamp()
		WHERE code = $1 AND is_active`, userCode, cityCode, basemodel.Actor(ctx))
	if err != nil {
		return fmt.Errorf("write assigned city: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}
