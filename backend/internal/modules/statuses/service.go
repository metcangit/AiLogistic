package statuses

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"logistics/internal/shared/basemodel"
	"logistics/internal/shared/codes"
	apperrors "logistics/internal/shared/errors"
)

const (
	resolutionTTL = 30 * time.Second
	maxCacheSize  = 256
	// Leave room for the type and index metadata in the composite btree key.
	maxNameBytes = 1024
)

type store interface {
	inTx(context.Context, func(context.Context) error) error
	create(context.Context, Status) (Status, error)
	list(context.Context, *string) ([]Status, error)
	get(context.Context, string) (Status, error)
	lock(context.Context, string) (Status, error)
	update(context.Context, Status) (Status, error)
	resolveCode(ctx context.Context, statusType, name, cachedCode string) (string, error)
}

type cacheKey struct {
	statusType string
	name       string
}

type cacheEntry struct {
	code      string
	expiresAt time.Time
}

type Service struct {
	repo    store
	cacheMu sync.Mutex
	cache   map[cacheKey]cacheEntry
}

func NewService(repo store) *Service {
	return &Service{repo: repo, cache: make(map[cacheKey]cacheEntry)}
}

func (s *Service) Create(ctx context.Context, input Input) (Status, error) {
	active := true
	status := Status{Base: basemodel.NewAudit(basemodel.Actor(ctx)), IsActive: &active}
	input.apply(&status)
	if err := validate(&status); err != nil {
		return Status{}, err
	}
	result, err := s.repo.create(ctx, status)
	return result, repositoryError("create status", err)
}

func (s *Service) List(ctx context.Context, statusType *string) ([]Status, error) {
	if statusType != nil && !validType(*statusType) {
		return nil, invalidType()
	}
	statuses, err := s.repo.list(ctx, statusType)
	return statuses, repositoryError("list statuses", err)
}

func (s *Service) Get(ctx context.Context, code string) (Status, error) {
	if !codes.Validate(codes.STS, code) {
		return Status{}, invalid("code must be a status code")
	}
	status, err := s.repo.get(ctx, code)
	return status, repositoryError("get status", err)
}

func (s *Service) Update(ctx context.Context, code string, input Input) (Status, error) {
	if !codes.Validate(codes.STS, code) {
		return Status{}, invalid("code must be a status code")
	}
	if input == (Input{}) {
		return Status{}, invalid("provide at least one status field to update")
	}
	var result Status
	err := s.repo.inTx(ctx, func(ctx context.Context) error {
		status, err := s.repo.lock(ctx, code)
		if err != nil {
			return err
		}
		input.apply(&status)
		if err := validate(&status); err != nil {
			return err
		}
		status.Touch(basemodel.Actor(ctx))
		result, err = s.repo.update(ctx, status)
		return err
	})
	return result, repositoryError("update status", err)
}

func (s *Service) GetByTypeAndName(ctx context.Context, statusType, name string) (string, error) {
	if !validType(statusType) {
		return "", invalidType()
	}
	name = strings.TrimSpace(name)
	if err := validateName(name); err != nil {
		return "", err
	}
	key := cacheKey{statusType: statusType, name: strings.ToLower(name)}
	now := time.Now().UTC()
	s.cacheMu.Lock()
	entry := s.cache[key]
	s.cacheMu.Unlock()

	if now.Before(entry.expiresAt) {
		// Verify cached identities and activity against the DB on every resolution.
		code, err := s.repo.resolveCode(ctx, statusType, name, entry.code)
		if !errors.Is(err, pgx.ErrNoRows) {
			return code, repositoryError("resolve status", err)
		}
	}
	code, err := s.repo.resolveCode(ctx, statusType, name, "")
	if err != nil {
		return "", repositoryError("resolve status", err)
	}
	s.cacheMu.Lock()
	if len(s.cache) >= maxCacheSize {
		clear(s.cache)
	}
	s.cache[key] = cacheEntry{code: code, expiresAt: time.Now().UTC().Add(resolutionTTL)}
	s.cacheMu.Unlock()
	return code, nil
}

type fieldError struct {
	message string
	cause   error
}

func (e fieldError) Error() string { return e.message }
func (e fieldError) Unwrap() error { return e.cause }

func invalid(message string) error {
	return fieldError{message: message, cause: apperrors.ErrValidation}
}

func invalidType() error {
	return invalid("type must be BOOKING_REQUEST, BOOKING_BID, BOOKING_CHANGE_REQUEST, or BOOKING_HISTORY")
}

func validate(status *Status) error {
	if status.Type == nil || !validType(*status.Type) {
		return invalidType()
	}
	if status.Name == nil {
		return invalid("name is required")
	}
	name := strings.TrimSpace(*status.Name)
	if err := validateName(name); err != nil {
		return err
	}
	status.Name = &name
	if status.Description != nil && strings.ContainsRune(*status.Description, 0) {
		return invalid("description cannot contain NUL characters")
	}
	return nil
}

func validateName(name string) error {
	if name == "" || len(name) > maxNameBytes || strings.ContainsRune(name, 0) {
		return invalid("name must be nonempty text of at most 1024 bytes without NUL characters")
	}
	return nil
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
		if pgErr.ConstraintName == "statuses_type_name_key" {
			return fieldError{message: "name is already in use for this type", cause: apperrors.ErrConflict}
		}
		return fmt.Errorf("%s: %w", operation, apperrors.ErrConflict)
	}
	return fmt.Errorf("%s: %w", operation, err)
}
