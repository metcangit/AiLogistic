package locations

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"logistics/internal/database"
	"logistics/internal/shared/codes"
)

type BranchAssignmentDetails struct {
	Code     string
	Name     *string
	CityCode *string
	City     *string
	Timezone string
	Active   bool
}

func (s *Service) LockAssignmentCity(ctx context.Context, code string) (bool, error) {
	if !codes.Validate(codes.CTY, code) {
		return false, invalid("cityCode must be a city code")
	}
	active, err := s.repo.lockAssignmentCity(ctx, code)
	return active, repositoryError("lock assignment city", err)
}

func (s *Service) LockAssignmentBranch(ctx context.Context, code string) (bool, error) {
	if !codes.Validate(codes.BRN, code) {
		return false, invalid("branchCode must be a branch code")
	}
	active, err := s.repo.lockAssignmentBranch(ctx, code)
	return active, repositoryError("lock assignment branch", err)
}

func (s *Service) BranchAssignmentDetails(ctx context.Context, branchCodes []string) ([]BranchAssignmentDetails, error) {
	branches, err := s.repo.branchAssignmentDetails(ctx, branchCodes)
	return branches, repositoryError("read branch assignment details", err)
}

func (r *Repository) lockAssignmentCity(ctx context.Context, code string) (bool, error) {
	return lockAssignmentLocation(ctx, "SELECT is_active IS TRUE FROM cities WHERE code = $1 FOR SHARE", code)
}

func (r *Repository) lockAssignmentBranch(ctx context.Context, code string) (bool, error) {
	return lockAssignmentLocation(ctx, "SELECT is_active IS TRUE FROM branches WHERE code = $1 FOR SHARE", code)
}

func lockAssignmentLocation(ctx context.Context, query, code string) (bool, error) {
	tx, err := database.Transaction(ctx)
	if err != nil {
		return false, err
	}
	var active bool
	if err := tx.QueryRow(ctx, query, code).Scan(&active); err != nil {
		return false, fmt.Errorf("read locked location: %w", err)
	}
	return active, nil
}

func (r *Repository) branchAssignmentDetails(ctx context.Context, branchCodes []string) ([]BranchAssignmentDetails, error) {
	var db locationDB = r.pool
	if tx, err := database.Transaction(ctx); err == nil {
		db = tx
	}
	rows, err := db.Query(ctx, `
		SELECT b.code, b.name, b.city_code, c.name AS city, b.timezone, b.is_active IS TRUE AS active
		FROM branches b LEFT JOIN cities c ON c.code = b.city_code
		WHERE b.code = ANY($1)`, branchCodes)
	if err != nil {
		return nil, fmt.Errorf("query branch assignment details: %w", err)
	}
	return pgx.CollectRows(rows, pgx.RowToStructByName[BranchAssignmentDetails])
}
