package addresses

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/jackc/pgx/v5"

	"logistics/internal/shared/basemodel"
	"logistics/internal/shared/codes"
	apperrors "logistics/internal/shared/errors"
)

type cityChecker interface {
	LockAssignmentCity(context.Context, string) (bool, error)
}

type Service struct {
	repo   *Repository
	cities cityChecker
}

func NewService(repo *Repository, cities cityChecker) *Service {
	return &Service{repo: repo, cities: cities}
}

func (s *Service) Create(ctx context.Context, input Input) (Address, error) {
	active := true
	a := Address{Base: basemodel.NewAudit(basemodel.Actor(ctx)), IsActive: &active}
	input.apply(&a)
	if err := validate(a); err != nil {
		return Address{}, err
	}

	var result Address
	err := s.repo.inTx(ctx, func(ctx context.Context) error {
		if err := s.requireActiveCity(ctx, a.CityCode); err != nil {
			return err
		}
		var err error
		result, err = s.repo.create(ctx, a)
		return err
	})
	return result, mapError(err)
}

func (s *Service) List(ctx context.Context) ([]Address, error) {
	return s.repo.list(ctx)
}

func (s *Service) Get(ctx context.Context, code string) (Address, error) {
	if !codes.Validate(codes.ADR, code) {
		return Address{}, invalid("code must be an address code")
	}
	a, err := s.repo.get(ctx, code)
	return a, mapError(err)
}

func (s *Service) Update(ctx context.Context, code string, input Input) (Address, error) {
	if !codes.Validate(codes.ADR, code) {
		return Address{}, invalid("code must be an address code")
	}
	if input == (Input{}) {
		return Address{}, invalid("provide at least one address field to update")
	}
	var result Address
	err := s.repo.inTx(ctx, func(ctx context.Context) error {
		a, err := s.repo.lock(ctx, code)
		if err != nil {
			return err
		}
		input.apply(&a)
		if err := validate(a); err != nil {
			return err
		}
		deactivating := input.IsActive.value != nil && !*input.IsActive.value
		if input.CityCode.present || !deactivating {
			if err := s.requireActiveCity(ctx, a.CityCode); err != nil {
				return err
			}
		}
		if input.CityCode.present {
			mismatch, err := s.repo.hasBranchInDifferentCity(ctx, code, *a.CityCode)
			if err != nil {
				return err
			}
			if mismatch {
				return invalid("cityCode must match the city of branches using this address")
			}
		}
		a.Touch(basemodel.Actor(ctx))
		result, err = s.repo.update(ctx, a)
		return err
	})
	return result, mapError(err)
}

// LockAddress returns reference details while holding the address in the caller's transaction.
func (s *Service) LockAddress(ctx context.Context, code string) (cityCode *string, active bool, err error) {
	if !codes.Validate(codes.ADR, code) {
		return nil, false, invalid("addressCode must be an address code")
	}
	a, err := s.repo.lock(ctx, code)
	return a.CityCode, a.IsActive != nil && *a.IsActive, mapError(err)
}

func (s *Service) requireActiveCity(ctx context.Context, code *string) error {
	if code == nil || !codes.Validate(codes.CTY, *code) {
		return invalid("cityCode must be a city code")
	}
	active, err := s.cities.LockAssignmentCity(ctx, *code)
	if errors.Is(err, apperrors.ErrNotFound) || (err == nil && !active) {
		return invalid("cityCode must identify an existing active city")
	}
	return err
}

func validate(a Address) error {
	for _, item := range []struct {
		name  string
		value *string
	}{{"line1", a.Line1}, {"line2", a.Line2}, {"landmark", a.Landmark}, {"pincode", a.Pincode}} {
		if item.value != nil && strings.ContainsRune(*item.value, 0) {
			return invalid(item.name + " cannot contain NUL characters")
		}
	}
	if a.Latitude != nil && (math.IsNaN(*a.Latitude) || math.Abs(*a.Latitude) > 90) {
		return invalid("latitude must be between -90 and 90")
	}
	if a.Longitude != nil && (math.IsNaN(*a.Longitude) || math.Abs(*a.Longitude) > 180) {
		return invalid("longitude must be between -180 and 180")
	}
	return nil
}

type validationError string

func (e validationError) Error() string { return string(e) }
func (e validationError) Unwrap() error { return apperrors.ErrValidation }

func invalid(message string) error { return validationError(message) }

func mapError(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("get address: %w", apperrors.ErrNotFound)
	}
	return err
}
