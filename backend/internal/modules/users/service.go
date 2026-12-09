package users

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"golang.org/x/crypto/bcrypt"

	"logistics/internal/rbac"
	"logistics/internal/shared/basemodel"
	"logistics/internal/shared/codes"
	apperrors "logistics/internal/shared/errors"
)

const defaultLimit = 20
const PasswordCost = 12

var usernamePattern = regexp.MustCompile(`^[a-z0-9._-]{3,30}$`)

func IsValidUsername(username string) bool {
	return usernamePattern.MatchString(username)
}

type UserRepository interface {
	Create(context.Context, User) (User, error)
	GetByCode(context.Context, string) (User, error)
	GetByEmail(context.Context, string) (User, error)
	List(context.Context, int, int) (UserPage, error)
	Update(context.Context, string, UserChanges) (User, error)
	SetActive(context.Context, string, bool) (User, error)
	lockAssignmentUser(context.Context, string) (bool, error)
	setAssignedCity(context.Context, string, string) error
}

type Service struct {
	repo UserRepository
}

func NewService(repo UserRepository) *Service {
	return &Service{repo: repo}
}

func (s *Service) Create(ctx context.Context, input CreateUserInput) (User, error) {
	email, err := normalizeEmail(input.Email)
	if err != nil {
		return User{}, err
	}
	if !IsValidUsername(input.Username) {
		return User{}, invalidUsername()
	}
	name := strings.TrimSpace(input.FullName)
	if name == "" {
		return User{}, invalid("full_name", "is required")
	}
	if err := validateRole(input.Role); err != nil {
		return User{}, err
	}
	if err := validatePassword(input.Password); err != nil {
		return User{}, err
	}

	_, err = s.repo.GetByEmail(ctx, email)
	if err == nil {
		return User{}, emailConflict()
	}
	if !errors.Is(err, pgx.ErrNoRows) && !errors.Is(err, apperrors.ErrNotFound) {
		return User{}, fmt.Errorf("check user email: %w", err)
	}
	hash, err := hashPassword(input.Password)
	if err != nil {
		return User{}, err
	}
	user, err := s.repo.Create(ctx, User{
		Base:     basemodel.NewAudit(basemodel.Actor(ctx)),
		Username: input.Username, Email: email, FullName: name, Role: input.Role, PasswordHash: hash,
	})
	return user, mapRepositoryError("create user", err)
}

func (s *Service) Update(ctx context.Context, code string, input UpdateUserInput) (User, error) {
	if err := validateCode(code); err != nil {
		return User{}, err
	}
	if input == (UpdateUserInput{}) {
		return User{}, invalid("body", "provide at least one user field to update")
	}
	changes := UserChanges{Role: input.Role, IsActive: input.IsActive}
	if input.Username != nil {
		if !IsValidUsername(*input.Username) {
			return User{}, invalidUsername()
		}
		changes.Username = input.Username
	}
	if input.Email != nil {
		email, err := normalizeEmail(*input.Email)
		if err != nil {
			return User{}, err
		}
		changes.Email = &email
	}
	if input.FullName != nil {
		name := strings.TrimSpace(*input.FullName)
		if name == "" {
			return User{}, invalid("full_name", "is required")
		}
		changes.FullName = &name
	}
	if input.Role != nil {
		if err := validateRole(*input.Role); err != nil {
			return User{}, err
		}
	}
	if input.Password != nil {
		if err := validatePassword(*input.Password); err != nil {
			return User{}, err
		}
		hash, err := hashPassword(*input.Password)
		if err != nil {
			return User{}, err
		}
		changes.PasswordHash = &hash
	}
	user, err := s.repo.Update(ctx, code, changes)
	return user, mapRepositoryError("update user", err)
}

func (s *Service) SetActive(ctx context.Context, code string, active bool) (User, error) {
	if err := validateCode(code); err != nil {
		return User{}, err
	}
	user, err := s.repo.SetActive(ctx, code, active)
	return user, mapRepositoryError("set user active status", err)
}

func (s *Service) List(ctx context.Context, limit, offset int) (UserPage, error) {
	if limit < 1 || limit > 100 {
		return UserPage{}, invalid("limit", "must be between 1 and 100")
	}
	if offset < 0 {
		return UserPage{}, invalid("offset", "must be zero or greater")
	}
	page, err := s.repo.List(ctx, limit, offset)
	return page, mapRepositoryError("list users", err)
}

func (s *Service) GetByCode(ctx context.Context, code string) (User, error) {
	if err := validateCode(code); err != nil {
		return User{}, err
	}
	user, err := s.repo.GetByCode(ctx, code)
	return user, mapRepositoryError("get user", err)
}

type fieldError struct {
	field   string
	message string
	cause   error
}

func (e *fieldError) Error() string { return e.field + ": " + e.message }
func (e *fieldError) Unwrap() error { return e.cause }

func invalid(field, message string) error {
	return &fieldError{field: field, message: message, cause: apperrors.ErrValidation}
}

func emailConflict() error {
	return &fieldError{field: "email", message: "is already in use", cause: apperrors.ErrConflict}
}

func invalidUsername() error {
	return invalid("username", "must be 3 to 30 characters using lowercase letters, digits, periods, underscores, or hyphens")
}

func validateCode(code string) error {
	if !codes.Validate(codes.USR, code) {
		return invalid("code", "must be USR- followed by at least six digits")
	}
	return nil
}

func normalizeEmail(email string) (string, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	address, err := mail.ParseAddress(email)
	if err != nil || address.Address != email {
		return "", invalid("email", "must be a valid email address")
	}
	return email, nil
}

func validateRole(role string) error {
	if !rbac.IsValidRole(role) {
		return invalid("role", "must be admin, manager, dispatcher, driver, or customer")
	}
	return nil
}

func validatePassword(password string) error {
	if utf8.RuneCountInString(password) < 10 || len(password) > 72 {
		return invalid("password", "must be at least 10 characters and at most 72 bytes")
	}
	return nil
}

func hashPassword(password string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), PasswordCost)
	if err != nil {
		return "", fmt.Errorf("hash user password: %w", err)
	}
	return string(hash), nil
}

func mapRepositoryError(operation string, err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("%s: %w", operation, apperrors.ErrNotFound)
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		switch pgErr.ConstraintName {
		case "users_email_key":
			return emailConflict()
		case "users_username_key":
			return &fieldError{field: "username", message: "is already in use", cause: apperrors.ErrConflict}
		}
		return fmt.Errorf("%s: %w", operation, apperrors.ErrConflict)
	}
	return fmt.Errorf("%s: %w", operation, err)
}
