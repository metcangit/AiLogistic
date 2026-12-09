package users

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"logistics/internal/database"
	"logistics/internal/shared/basemodel"
	"logistics/internal/shared/codes"
)

func (s *Service) LockAssignmentUser(ctx context.Context, code string) (bool, error) {
	if err := validateCode(code); err != nil {
		return false, err
	}
	active, err := s.repo.lockAssignmentUser(ctx, code)
	return active, mapRepositoryError("lock assignment user", err)
}

func (s *Service) SetAssignedCity(ctx context.Context, userCode, cityCode string) error {
	if err := validateCode(userCode); err != nil {
		return err
	}
	if !codes.Validate(codes.CTY, cityCode) {
		return invalid("cityCode", "must be a city code")
	}
	return mapRepositoryError("set assigned city", s.repo.setAssignedCity(ctx, userCode, cityCode))
}

func (r *Repository) lockAssignmentUser(ctx context.Context, code string) (bool, error) {
	tx, err := database.Transaction(ctx)
	if err != nil {
		return false, err
	}
	var active bool
	err = tx.QueryRow(ctx, "SELECT is_active FROM users WHERE code = $1 FOR UPDATE", code).Scan(&active)
	if err != nil {
		return false, fmt.Errorf("read locked user: %w", err)
	}
	return active, nil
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
