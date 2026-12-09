package users

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"golang.org/x/crypto/bcrypt"

	"logistics/internal/middleware"
	"logistics/internal/rbac"
	"logistics/internal/shared/basemodel"
	apperrors "logistics/internal/shared/errors"
)

type fakeRepository struct {
	UserRepository
	findEmail func(context.Context, string) (User, error)
	create    func(context.Context, User) (User, error)
	findCode  func(context.Context, string) (User, error)
	update    func(context.Context, string, UserChanges) (User, error)
}

func (r fakeRepository) GetByEmail(ctx context.Context, email string) (User, error) {
	return r.findEmail(ctx, email)
}

func (r fakeRepository) Create(ctx context.Context, user User) (User, error) {
	return r.create(ctx, user)
}

func (r fakeRepository) GetByCode(ctx context.Context, code string) (User, error) {
	return r.findCode(ctx, code)
}

func (r fakeRepository) Update(ctx context.Context, code string, changes UserChanges) (User, error) {
	return r.update(ctx, code, changes)
}

func (r fakeRepository) inTx(ctx context.Context, run func(context.Context) error) error {
	return run(ctx)
}

func (r fakeRepository) lockMutationUsers(ctx context.Context, actorCode, targetCode string) (User, User, error) {
	actor, _ := middleware.AuthUserFromContext(ctx)
	return User{Model: basemodel.Model{Base: basemodel.Base{Code: actorCode}}, Role: actor.Role, IsActive: true},
		User{Model: basemodel.Model{Base: basemodel.Base{Code: targetCode}}, Role: rbac.RoleCustomer, IsActive: true}, nil
}

func TestServiceCreate(t *testing.T) {
	input := CreateUserInput{
		Username: "new.user", Email: "  NEW@Example.com ", FullName: " New User ", Role: rbac.RoleCustomer, Password: "test-password-12",
	}
	for _, tt := range []struct {
		name      string
		email     string
		role      string
		lookupErr error
		insertErr error
		want      error
	}{
		{name: "normalizes fields and hashes password", email: input.Email, role: input.Role, lookupErr: pgx.ErrNoRows},
		{name: "email already exists", email: input.Email, role: input.Role, want: apperrors.ErrConflict},
		{name: "concurrent duplicate insert", email: input.Email, role: input.Role, lookupErr: pgx.ErrNoRows,
			insertErr: &pgconn.PgError{Code: "23505", ConstraintName: "users_email_key"}, want: apperrors.ErrConflict},
		{name: "duplicate username", email: input.Email, role: input.Role, lookupErr: pgx.ErrNoRows,
			insertErr: &pgconn.PgError{Code: "23505", ConstraintName: "users_username_key"}, want: apperrors.ErrConflict},
		{name: "invalid role", email: input.Email, role: "owner", want: apperrors.ErrValidation},
		{name: "malformed email", email: "invalid", role: input.Role, want: apperrors.ErrValidation},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ctx := middleware.WithAuthUser(context.Background(), middleware.AuthUser{Username: "operator", Code: "USR-000023", Role: rbac.RoleAdmin})
			repo := fakeRepository{
				findEmail: func(_ context.Context, email string) (User, error) {
					if tt.want == apperrors.ErrValidation {
						t.Fatal("unexpected lookup for invalid input")
					}
					if email != "new@example.com" {
						t.Errorf("lookup email = %q", email)
					}
					return User{}, tt.lookupErr
				},
				create: func(_ context.Context, user User) (User, error) {
					if tt.lookupErr == nil {
						t.Fatal("unexpected insert after duplicate lookup")
					}
					if user.Email != "new@example.com" || user.FullName != "New User" || user.Code != "" || user.Username != input.Username {
						t.Error("insert did not use normalized values and leave code generation to the database")
					}
					if user.CreatedBy == nil || *user.CreatedBy != "operator" || user.UpdatedBy == nil || *user.UpdatedBy != "operator" {
						t.Error("audit actor should be the authenticated username")
					}
					cost, err := bcrypt.Cost([]byte(user.PasswordHash))
					if err != nil || cost != 12 {
						t.Errorf("bcrypt cost = %d, error = %v", cost, err)
					}
					if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(input.Password)); err != nil {
						t.Error("bcrypt hash did not match the supplied password")
					}
					user.Code = "USR-000001"
					return user, tt.insertErr
				},
			}
			testInput := input
			testInput.Email, testInput.Role = tt.email, tt.role
			user, err := NewService(repo, PendingCarrierChecker{}).Create(ctx, testInput)
			if !errors.Is(err, tt.want) {
				t.Fatalf("Create error = %v, want %v", err, tt.want)
			}
			if tt.name == "duplicate username" {
				var field *fieldError
				if !errors.As(err, &field) || field.field != "username" {
					t.Fatal("username conflict did not identify the field")
				}
			}
			if err == nil && user.Code != "USR-000001" {
				t.Errorf("Create code = %q", user.Code)
			}
		})
	}
}

func TestCreateRejectsInvalidUsername(t *testing.T) {
	for _, username := range []string{"", "ab", "User", "user+1", "abcdefghijklmnopqrstuvwxyz12345"} {
		_, err := NewService(fakeRepository{}, PendingCarrierChecker{}).Create(context.Background(), CreateUserInput{
			Email: "test@example.invalid", Username: username,
		})
		var field *fieldError
		if !errors.Is(err, apperrors.ErrValidation) || !errors.As(err, &field) || field.field != "username" {
			t.Errorf("username %q: expected validation error on username, got %v", username, err)
		}
	}
}

func TestServiceGetByCode(t *testing.T) {
	for _, tt := range []struct {
		name    string
		code    string
		repoErr error
		want    error
	}{
		{name: "existing user", code: "USR-000001"},
		{name: "bad code", code: "USR-00001", want: apperrors.ErrValidation},
		{name: "wrong prefix", code: "RTK-000001", want: apperrors.ErrValidation},
		{name: "not found", code: "USR-000002", repoErr: fmt.Errorf("scan user: %w", pgx.ErrNoRows), want: apperrors.ErrNotFound},
	} {
		t.Run(tt.name, func(t *testing.T) {
			repo := fakeRepository{findCode: func(_ context.Context, code string) (User, error) {
				if tt.want == apperrors.ErrValidation {
					t.Fatal("unexpected lookup for invalid code")
				}
				return User{Model: basemodel.Model{Base: basemodel.Base{Code: code}}}, tt.repoErr
			}}
			user, err := NewService(repo, PendingCarrierChecker{}).GetByCode(context.Background(), tt.code)
			if !errors.Is(err, tt.want) {
				t.Fatalf("GetByCode error = %v, want %v", err, tt.want)
			}
			if err == nil && user.Code != tt.code {
				t.Errorf("GetByCode code = %q, want %q", user.Code, tt.code)
			}
		})
	}
}

func TestServiceUpdate(t *testing.T) {
	email, name, active := " NEW@Example.com ", " New Name ", false
	repo := fakeRepository{update: func(_ context.Context, code string, changes UserChanges) (User, error) {
		if code != "USR-000002" || changes.Email == nil || *changes.Email != "new@example.com" ||
			changes.FullName == nil || *changes.FullName != "New Name" || changes.IsActive == nil || *changes.IsActive {
			t.Error("Update did not pass the code and normalized changes")
		}
		return User{}, pgx.ErrNoRows
	}}
	ctx := basemodel.WithActor(context.Background(), basemodel.SystemUsername)
	_, err := NewService(repo, PendingCarrierChecker{}).Update(ctx, "USR-000002",
		UpdateUserInput{Email: &email, FullName: &name, IsActive: &active})
	if !errors.Is(err, apperrors.ErrNotFound) {
		t.Errorf("Update error = %v, want not found", err)
	}
}
