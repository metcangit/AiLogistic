package users

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"golang.org/x/crypto/bcrypt"

	"logistics/internal/rbac"
	"logistics/internal/shared/basemodel"
	"logistics/internal/shared/codes"
	"logistics/internal/shared/emailaddr"
	apperrors "logistics/internal/shared/errors"
)

const defaultLimit = 20
const PasswordCost = 12

var usernamePattern = regexp.MustCompile(`^[a-z0-9._-]{3,30}$`)

func IsValidUsername(username string) bool {
	return username != basemodel.SystemUsername && usernamePattern.MatchString(username)
}

type UserRepository interface {
	Create(context.Context, User) (User, error)
	GetByCode(context.Context, string) (User, error)
	GetByEmail(context.Context, string) (User, error)
	List(context.Context, int, int) (UserPage, error)
	Update(context.Context, string, UserChanges) (User, error)
	SetActive(context.Context, string, bool) (User, error)
	inTx(context.Context, func(context.Context) error) error
	lockMutationUsers(context.Context, string, string) (actor, target User, err error)
	setHomeBranch(context.Context, string, *string) error
}

type Service struct {
	repo     UserRepository
	carriers CarrierChecker
}

func NewService(repo UserRepository, carriers CarrierChecker) *Service {
	return &Service{repo: repo, carriers: carriers}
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
	if err := validateFullName(name); err != nil {
		return User{}, err
	}
	if err := validateRole(input.Role); err != nil {
		return User{}, err
	}
	userType, err := resolveUserType(input.UserType, input.Role)
	if err != nil {
		return User{}, err
	}
	if err := validatePassword(input.Password); err != nil {
		return User{}, err
	}
	actor, system, err := mutationActor(ctx, rbac.UsersCreate)
	if err != nil {
		return User{}, err
	}
	if !system && !rbac.CanAssignRole(actor.Role, input.Role) {
		return User{}, apperrors.ErrForbidden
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
	var user User
	err = s.repo.inTx(ctx, func(ctx context.Context) error {
		current, _, err := s.authorizeUserMutation(ctx, "", rbac.UsersCreate)
		if err != nil {
			return err
		}
		if !rbac.CanAssignRole(current.Role, input.Role) {
			return apperrors.ErrForbidden
		}
		if err := s.validateCarrier(ctx, input.Role, userType, input.CarrierCode); err != nil {
			return err
		}
		user, err = s.repo.Create(ctx, User{
			Model:    basemodel.Model{Base: basemodel.NewAudit(basemodel.Actor(ctx))},
			Username: input.Username, Email: email, FullName: name, Role: input.Role, PasswordHash: hash, UserType: &userType,
			CarrierCode: input.CarrierCode, Phone: trimOptional(input.Phone), LicenseNumber: trimOptional(input.LicenseNumber),
		})
		return err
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
	changes := UserChanges{Role: input.Role, IsActive: input.IsActive, CarrierCode: input.CarrierCode,
		Phone: trimOptional(input.Phone), LicenseNumber: trimOptional(input.LicenseNumber)}
	if input.UserType != nil {
		if !slices.Contains(userTypes, *input.UserType) {
			return User{}, invalid("userType", "must be OFFICE_STAFF, FIELD_EXECUTIVE, VENDOR or CUSTOMER")
		}
		changes.UserType = input.UserType // checked against the role in mutateUser
	}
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
		if err := validateFullName(name); err != nil {
			return User{}, err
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
	return s.mutateUser(ctx, code, changes)
}

// typeForRole is the only user type each role may have: drivers are field executives, vendors and
// customers have their own type, and every other role (admin, manager, dispatcher) is office staff.
func typeForRole(role string) string {
	switch role {
	case rbac.RoleDriver:
		return TypeFieldExecutive
	case rbac.RoleVendor:
		return TypeVendor
	case rbac.RoleCustomer:
		return TypeCustomer
	}
	return TypeOfficeStaff
}

// resolveUserType returns the role's user type. An explicit type is accepted only when it is that type, so
// an office account can never be typed a field executive (and offered to a carrier as a driver), and a
// driver can never be typed office staff.
func resolveUserType(requested *string, role string) (string, error) {
	want := typeForRole(role)
	if requested == nil {
		return want, nil
	}
	if !slices.Contains(userTypes, *requested) {
		return "", invalid("userType", "must be OFFICE_STAFF, FIELD_EXECUTIVE, VENDOR or CUSTOMER")
	}
	if *requested != want {
		return "", invalid("userType", fmt.Sprintf("must be %s for the %s role", want, role))
	}
	return want, nil
}

func trimOptional(v *string) *string {
	if v == nil {
		return nil
	}
	t := strings.TrimSpace(*v)
	if t == "" {
		return nil
	}
	return &t
}

func (s *Service) SetActive(ctx context.Context, code string, active bool) (User, error) {
	if err := validateCode(code); err != nil {
		return User{}, err
	}
	return s.mutateUser(ctx, code, UserChanges{IsActive: &active})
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
	return invalid("username", "must be an available username of 3 to 30 lowercase letters, digits, periods, underscores, or hyphens")
}

func validateCode(code string) error {
	if !codes.Validate(codes.USR, code) {
		return invalid("code", "must be USR- followed by at least six digits")
	}
	return nil
}

func normalizeEmail(email string) (string, error) {
	email = emailaddr.Normalize(email)
	if !emailaddr.Valid(email) {
		return "", invalid("email", "must be a valid email address")
	}
	return email, nil
}

func validateFullName(name string) error {
	if name == "" || strings.ContainsRune(name, 0) {
		return invalid("full_name", "must be nonempty text without NUL characters")
	}
	return nil
}

func validateRole(role string) error {
	if !rbac.IsValidRole(role) {
		return invalid("role", "must be admin, manager, dispatcher, driver, customer, or vendor")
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
