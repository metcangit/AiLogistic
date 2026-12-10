package users

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"logistics/internal/middleware"
	"logistics/internal/rbac"
	apperrors "logistics/internal/shared/errors"
)

func ptrString(v string) *string { return &v }

func TestResolveUserTypeFollowsRole(t *testing.T) {
	for _, tt := range []struct {
		role      string
		requested *string
		want      string
		invalid   bool
	}{
		{role: rbac.RoleDriver, want: TypeFieldExecutive},
		{role: rbac.RoleVendor, want: TypeVendor},
		{role: rbac.RoleCustomer, want: TypeCustomer},
		{role: rbac.RoleDispatcher, want: TypeOfficeStaff},
		{role: rbac.RoleManager, want: TypeOfficeStaff},
		{role: rbac.RoleAdmin, want: TypeOfficeStaff},
		{role: rbac.RoleDriver, requested: ptrString(TypeFieldExecutive), want: TypeFieldExecutive},
		{role: rbac.RoleDispatcher, requested: ptrString(TypeFieldExecutive), invalid: true},
		{role: rbac.RoleDriver, requested: ptrString(TypeOfficeStaff), invalid: true},
		{role: rbac.RoleVendor, requested: ptrString(TypeCustomer), invalid: true},
		{role: rbac.RoleCustomer, requested: ptrString("PILOT"), invalid: true},
	} {
		got, err := resolveUserType(tt.requested, tt.role)
		if tt.invalid {
			if !errors.Is(err, apperrors.ErrValidation) {
				t.Errorf("resolveUserType(%v, %s) error = %v, want a validation error", tt.requested, tt.role, err)
			}
			continue
		}
		if err != nil || got != tt.want {
			t.Errorf("resolveUserType(%v, %s) = %q, %v; want %q", tt.requested, tt.role, got, err, tt.want)
		}
	}
}

func TestCreateRefusesTypeThatDoesNotMatchRole(t *testing.T) {
	ctx := middleware.WithAuthUser(context.Background(), middleware.AuthUser{Username: "operator", Code: "USR-000023", Role: rbac.RoleAdmin})
	for _, tt := range []struct {
		name     string
		role     string
		userType *string
		wantType string
		wantErr  error
	}{
		{name: "dispatcher typed field executive", role: rbac.RoleDispatcher, userType: ptrString(TypeFieldExecutive), wantErr: apperrors.ErrValidation},
		{name: "driver typed office staff", role: rbac.RoleDriver, userType: ptrString(TypeOfficeStaff), wantErr: apperrors.ErrValidation},
		{name: "driver without a type", role: rbac.RoleDriver, wantType: TypeFieldExecutive},
		{name: "dispatcher typed office staff", role: rbac.RoleDispatcher, userType: ptrString(TypeOfficeStaff), wantType: TypeOfficeStaff},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var stored *string
			repo := fakeRepository{
				findEmail: func(context.Context, string) (User, error) { return User{}, pgx.ErrNoRows },
				create: func(_ context.Context, u User) (User, error) {
					stored = u.UserType
					u.Code = "USR-000100"
					return u, nil
				},
			}
			_, err := NewService(repo, PendingCarrierChecker{}).Create(ctx, CreateUserInput{
				Username: "new.person", Email: "new.person@example.com", FullName: "New Person", Role: tt.role,
				Password: "test-password-12", UserType: tt.userType,
			})
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("Create error = %v, want %v", err, tt.wantErr)
			}
			if tt.wantErr == nil && (stored == nil || *stored != tt.wantType) {
				t.Fatalf("stored user type = %v, want %s", stored, tt.wantType)
			}
		})
	}
}

func TestUpdateKeepsTypeWithRole(t *testing.T) {
	// fakeRepository.lockMutationUsers returns a customer as the target.
	ctx := middleware.WithAuthUser(context.Background(), middleware.AuthUser{Username: "operator", Code: "USR-000023", Role: rbac.RoleAdmin})
	for _, tt := range []struct {
		name     string
		input    UpdateUserInput
		wantType string
		wantErr  error
	}{
		{name: "type that does not match the current role", input: UpdateUserInput{UserType: ptrString(TypeFieldExecutive)}, wantErr: apperrors.ErrValidation},
		{name: "role change moves the type", input: UpdateUserInput{Role: ptrString(rbac.RoleDriver)}, wantType: TypeFieldExecutive},
		{name: "role change with a mismatched type", input: UpdateUserInput{Role: ptrString(rbac.RoleDriver), UserType: ptrString(TypeOfficeStaff)}, wantErr: apperrors.ErrValidation},
		{name: "role change with the matching type", input: UpdateUserInput{Role: ptrString(rbac.RoleDispatcher), UserType: ptrString(TypeOfficeStaff)}, wantType: TypeOfficeStaff},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var saved UserChanges
			repo := fakeRepository{update: func(_ context.Context, code string, c UserChanges) (User, error) {
				saved = c
				return User{}, nil
			}}
			_, err := NewService(repo, PendingCarrierChecker{}).Update(ctx, "USR-000050", tt.input)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("Update error = %v, want %v", err, tt.wantErr)
			}
			if tt.wantErr == nil && (saved.UserType == nil || *saved.UserType != tt.wantType) {
				t.Fatalf("saved user type = %v, want %s", saved.UserType, tt.wantType)
			}
		})
	}
}
