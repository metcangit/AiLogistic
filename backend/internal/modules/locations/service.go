package locations

import (
	"context"
	"errors"
	"fmt"
	"time"
	_ "time/tzdata"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"logistics/internal/shared/basemodel"
	"logistics/internal/shared/codes"
	apperrors "logistics/internal/shared/errors"
)

const defaultTimezone = "Asia/Kolkata"

type locationQueries interface {
	createCity(context.Context, City) (City, error)
	getCity(context.Context, string, bool) (City, error)
	listCities(context.Context) ([]City, error)
	updateCity(context.Context, City) (City, error)
	createBranch(context.Context, Branch) (Branch, error)
	getBranch(context.Context, string, bool) (Branch, error)
	listBranches(context.Context) ([]Branch, error)
	updateBranch(context.Context, Branch) (Branch, error)
}

type locationStore interface {
	locationQueries
	inTx(context.Context, func(locationQueries) error) error
	lockAssignmentCity(context.Context, string) (bool, error)
	lockAssignmentBranch(context.Context, string) (bool, error)
	branchAssignmentDetails(context.Context, []string) ([]BranchAssignmentDetails, error)
}

type Service struct {
	repo locationStore
}

func NewService(repo locationStore) *Service {
	return &Service{repo: repo}
}

func (s *Service) CreateCity(ctx context.Context, input CityInput) (City, error) {
	country, active := "India", true
	city := City{Country: &country, IsActive: &active}
	city.Base = basemodel.NewAudit(basemodel.Actor(ctx))
	input.apply(&city)
	result, err := s.repo.createCity(ctx, city)
	return result, repositoryError("create city", err)
}

func (s *Service) ListCities(ctx context.Context) ([]City, error) {
	cities, err := s.repo.listCities(ctx)
	return cities, repositoryError("list cities", err)
}

func (s *Service) GetCity(ctx context.Context, code string) (City, error) {
	if !codes.Validate(codes.CTY, code) {
		return City{}, invalid("code must be a city code")
	}
	city, err := s.repo.getCity(ctx, code, false)
	return city, repositoryError("get city", err)
}

func (s *Service) UpdateCity(ctx context.Context, code string, input CityInput) (City, error) {
	if !codes.Validate(codes.CTY, code) {
		return City{}, invalid("code must be a city code")
	}
	if input == (CityInput{}) {
		return City{}, invalid("provide at least one city field to update")
	}

	var result City
	err := s.repo.inTx(ctx, func(q locationQueries) error {
		city, err := q.getCity(ctx, code, true)
		if err != nil {
			return err
		}
		input.apply(&city)
		city.Touch(basemodel.Actor(ctx))
		result, err = q.updateCity(ctx, city)
		return err
	})
	return result, repositoryError("update city", err)
}

func (s *Service) CreateBranch(ctx context.Context, input BranchInput) (Branch, error) {
	if err := validateTimezone(input.Timezone); err != nil {
		return Branch{}, err
	}
	active := true
	branch := Branch{Timezone: defaultTimezone, IsActive: &active}
	branch.Base = basemodel.NewAudit(basemodel.Actor(ctx))
	input.apply(&branch)
	if !validCityCode(branch.CityCode) {
		return Branch{}, invalid("city_code must be a city code")
	}

	var result Branch
	err := s.repo.inTx(ctx, func(q locationQueries) error {
		if err := requireActiveCity(ctx, q, *branch.CityCode); err != nil {
			return err
		}
		var err error
		result, err = q.createBranch(ctx, branch)
		return err
	})
	return result, repositoryError("create branch", err)
}

func (s *Service) ListBranches(ctx context.Context) ([]Branch, error) {
	branches, err := s.repo.listBranches(ctx)
	return branches, repositoryError("list branches", err)
}

func (s *Service) GetBranch(ctx context.Context, code string) (Branch, error) {
	if !codes.Validate(codes.BRN, code) {
		return Branch{}, invalid("code must be a branch code")
	}
	branch, err := s.repo.getBranch(ctx, code, false)
	return branch, repositoryError("get branch", err)
}

func (s *Service) UpdateBranch(ctx context.Context, code string, input BranchInput) (Branch, error) {
	if !codes.Validate(codes.BRN, code) {
		return Branch{}, invalid("code must be a branch code")
	}
	if input == (BranchInput{}) {
		return Branch{}, invalid("provide at least one branch field to update")
	}
	if err := validateTimezone(input.Timezone); err != nil {
		return Branch{}, err
	}

	var result Branch
	err := s.repo.inTx(ctx, func(q locationQueries) error {
		branch, err := q.getBranch(ctx, code, true)
		if err != nil {
			return err
		}
		input.apply(&branch)
		// Allow deactivation of an existing branch whose city is unavailable.
		deactivating := input.IsActive.value != nil && !*input.IsActive.value
		if input.CityCode.set || !deactivating {
			if !validCityCode(branch.CityCode) {
				return invalid("city_code must be a city code")
			}
			if err := requireActiveCity(ctx, q, *branch.CityCode); err != nil {
				return err
			}
		}
		branch.Touch(basemodel.Actor(ctx))
		result, err = q.updateBranch(ctx, branch)
		return err
	})
	return result, repositoryError("update branch", err)
}

func validCityCode(code *string) bool {
	return code != nil && codes.Validate(codes.CTY, *code)
}

func validateTimezone(timezone field[string]) error {
	if !timezone.set {
		return nil
	}
	if timezone.value != nil && *timezone.value != "" && *timezone.value != "Local" {
		if _, err := time.LoadLocation(*timezone.value); err == nil {
			return nil
		}
	}
	return invalid("timezone must be a valid IANA name")
}

func requireActiveCity(ctx context.Context, q locationQueries, code string) error {
	city, err := q.getCity(ctx, code, true)
	if errors.Is(err, pgx.ErrNoRows) || errors.Is(err, apperrors.ErrNotFound) {
		return invalid("city_code does not identify an existing city")
	}
	if err != nil {
		return err
	}
	if city.IsActive == nil || !*city.IsActive {
		return invalid("city_code must identify an active city")
	}
	return nil
}

type publicError struct {
	message string
	cause   error
}

func (e *publicError) Error() string { return e.message }
func (e *publicError) Unwrap() error { return e.cause }

func invalid(message string) error {
	return &publicError{message: message, cause: apperrors.ErrValidation}
}

func repositoryError(operation string, err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("%s: %w", operation, apperrors.ErrNotFound)
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		if pgErr.ConstraintName == "cities_name_state_key" {
			return &publicError{message: "a city with this name and state already exists", cause: apperrors.ErrConflict}
		}
		return fmt.Errorf("%s: %w", operation, apperrors.ErrConflict)
	}
	return fmt.Errorf("%s: %w", operation, err)
}
