package auth

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/bcrypt"

	"logistics/internal/modules/userbranches"
	"logistics/internal/modules/users"
	"logistics/internal/rbac"
	"logistics/internal/shared/basemodel"
	apperrors "logistics/internal/shared/errors"
)

const testJWTSecret = "auth-tests-only-signing-key-32-bytes"

type lookupStub struct {
	byEmail func(string) (users.User, error)
	byCode  func(string) (users.User, error)
}

func (s lookupStub) GetByEmail(_ context.Context, email string) (users.User, error) {
	return s.byEmail(email)
}

func (s lookupStub) GetByCode(_ context.Context, code string) (users.User, error) {
	return s.byCode(code)
}

type sessionStub struct {
	refreshStore
	create func(users.User, refreshSession) error
}

type branchContextStub struct{}

func (branchContextStub) BranchContext(context.Context, string) ([]userbranches.AssignedBranch, error) {
	return nil, nil
}

func (branchContextStub) ResolveActiveBranch(context.Context, string, string) (string, string, error) {
	return "", "", nil
}

func (s sessionStub) createRefreshSession(_ context.Context, user users.User, session refreshSession) error {
	return s.create(user, session)
}

func newTestService(t *testing.T, accounts userLookup, sessions refreshStore) *Service {
	t.Helper()
	service, err := NewService(accounts, sessions, testJWTSecret, 15*time.Minute, 7*24*time.Hour, slog.Default(), branchContextStub{})
	if err != nil {
		t.Fatal(err)
	}
	return service
}

func TestLogin(t *testing.T) {
	const password = "test-account-password"
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	user := users.User{
		Model: basemodel.Model{Base: basemodel.Base{Code: "USR-000123"}}, Username: "example.user", Email: "user@example.invalid", FullName: "Example User",
		Role: rbac.RoleDriver, IsActive: true, PasswordHash: string(hash),
	}
	var stored refreshSession
	var storeErr error
	var inserted int
	var found users.User
	var lookupErr error
	service := newTestService(t, lookupStub{byEmail: func(email string) (users.User, error) {
		if email != user.Email {
			t.Errorf("lookup email = %q, want %q", email, user.Email)
		}
		return found, lookupErr
	}}, sessionStub{create: func(current users.User, session refreshSession) error {
		if current.Code != user.Code {
			t.Errorf("refresh session belongs to %q, want %q", current.Code, user.Code)
		}
		inserted++
		stored = session
		return storeErr
	}})

	for _, tt := range []struct {
		name      string
		password  string
		active    bool
		lookupErr error
		storeErr  error
		wantErr   error
		wantStore int
	}{
		{name: "success", password: password, active: true, wantStore: 1},
		{name: "wrong password", password: "incorrect", active: true, wantErr: apperrors.ErrUnauthorized},
		{name: "unknown email", password: password, lookupErr: fmt.Errorf("scan: %w", pgx.ErrNoRows), wantErr: apperrors.ErrUnauthorized},
		{name: "inactive user", password: password, wantErr: apperrors.ErrUnauthorized},
		{name: "account changed before storing session", password: password, active: true, storeErr: pgx.ErrNoRows, wantErr: apperrors.ErrUnauthorized, wantStore: 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			found, lookupErr, storeErr, inserted = user, tt.lookupErr, tt.storeErr, 0
			found.IsActive = tt.active
			before := time.Now().UTC()
			result, err := service.Login(context.Background(), LoginInput{Email: " USER@Example.Invalid ", Password: tt.password})
			if !errors.Is(err, tt.wantErr) || inserted != tt.wantStore {
				t.Fatalf("login error = %v, refresh writes = %d, want %v and %d", err, inserted, tt.wantErr, tt.wantStore)
			}
			if err != nil {
				if result != (LoginResult{}) {
					t.Fatal("failed login returned session data")
				}
				return
			}
			if result.User != profile(user) || result.ExpiresIn != 900 {
				t.Fatal("unexpected profile or access TTL")
			}
			code, username, role, err := service.ParseAccessToken(result.AccessToken)
			if err != nil || code != user.Code || username != user.Username || role != user.Role {
				t.Fatalf("access token parsed to code %q and role %q with error %v", code, role, err)
			}
			refresh, err := base64.RawURLEncoding.DecodeString(result.RefreshToken)
			if err != nil || len(refresh) != 32 {
				t.Fatal("refresh token is not 32 base64url-encoded bytes")
			}
			family, err := base64.RawURLEncoding.DecodeString(stored.FamilyCode)
			if err != nil || len(family) != 16 {
				t.Fatal("family code is not 16 base64url-encoded bytes")
			}
			hash := sha256.Sum256([]byte(result.RefreshToken))
			if stored.TokenHash != hex.EncodeToString(hash[:]) ||
				stored.ExpiresAt.Before(before.Add(service.refreshTTL)) ||
				stored.ExpiresAt.After(time.Now().UTC().Add(service.refreshTTL)) {
				t.Fatal("incorrect refresh digest or expiration")
			}
		})
	}
}

func TestParseAccessToken(t *testing.T) {
	service := newTestService(t, nil, nil)
	now := time.Now().UTC()
	for _, tt := range []struct {
		name       string
		method     jwt.SigningMethod
		issue      *jwt.NumericDate
		expiration *jwt.NumericDate
		tamper     bool
		noUsername bool
	}{
		{name: "expired", method: jwt.SigningMethodHS256, issue: jwt.NewNumericDate(now.Add(-time.Hour)), expiration: jwt.NewNumericDate(now.Add(-time.Minute))},
		{name: "wrong algorithm", method: jwt.SigningMethodHS384, issue: jwt.NewNumericDate(now), expiration: jwt.NewNumericDate(now.Add(time.Minute))},
		{name: "unsigned", method: jwt.SigningMethodNone, issue: jwt.NewNumericDate(now), expiration: jwt.NewNumericDate(now.Add(time.Minute))},
		{name: "tampered", method: jwt.SigningMethodHS256, issue: jwt.NewNumericDate(now), expiration: jwt.NewNumericDate(now.Add(time.Minute)), tamper: true},
		{name: "missing exp", method: jwt.SigningMethodHS256, issue: jwt.NewNumericDate(now)},
		{name: "missing iat", method: jwt.SigningMethodHS256, expiration: jwt.NewNumericDate(now.Add(time.Minute))},
		{name: "missing username", method: jwt.SigningMethodHS256, issue: jwt.NewNumericDate(now), expiration: jwt.NewNumericDate(now.Add(time.Minute)), noUsername: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			key := any([]byte(testJWTSecret))
			if tt.method == jwt.SigningMethodNone {
				key = jwt.UnsafeAllowNoneSignatureType
			}
			username := "example.user"
			if tt.noUsername {
				username = ""
			}
			raw, err := jwt.NewWithClaims(tt.method, accessClaims{
				Username: username,
				Role:     rbac.RoleAdmin,
				RegisteredClaims: jwt.RegisteredClaims{
					Subject: "USR-000001", IssuedAt: tt.issue, ExpiresAt: tt.expiration,
				},
			}).SignedString(key)
			if err != nil {
				t.Fatal(err)
			}
			if tt.tamper {
				parts := strings.Split(raw, ".")
				signature, err := base64.RawURLEncoding.DecodeString(parts[2])
				if err != nil {
					t.Fatal(err)
				}
				signature[0] ^= 1
				parts[2] = base64.RawURLEncoding.EncodeToString(signature)
				raw = strings.Join(parts, ".")
			}
			if _, _, _, err := service.ParseAccessToken(raw); !errors.Is(err, apperrors.ErrUnauthorized) {
				t.Fatalf("ParseAccessToken error = %v, want unauthorized", err)
			}
		})
	}
}
