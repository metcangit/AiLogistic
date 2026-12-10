package auth

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"logistics/internal/database"
	"logistics/internal/middleware"
	"logistics/internal/modules/users"
	"logistics/internal/ratelimit"
	"logistics/internal/rbac"
	"logistics/internal/shared/basemodel"
)

// AUTH_TEST_DATABASE_URL must point to a disposable PostgreSQL database with the migrations applied.
func TestRefreshLifecyclePostgres(t *testing.T) {
	databaseURL := os.Getenv("AUTH_TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("set AUTH_TEST_DATABASE_URL to run PostgreSQL integration tests")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool, err := database.Open(ctx, databaseURL)
	if err != nil {
		t.Fatal("connect to test PostgreSQL")
	}
	defer pool.Close()
	var zone string
	if err := pool.QueryRow(ctx, "SHOW timezone").Scan(&zone); err != nil || zone != "UTC" {
		t.Fatalf("session timezone = %q, want UTC (query error: %v)", zone, err)
	}

	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, nil))
	sessions := NewRepository(pool)
	accounts := users.NewRepository(pool, sessions)
	service, err := NewService(accounts, sessions, testJWTSecret, 15*time.Minute, 24*time.Hour, logger, branchContextStub{})
	if err != nil {
		t.Fatal(err)
	}
	router := chi.NewRouter()
	router.Route("/api/v1", NewHandler(service, logger, true, ratelimit.NewMemory(5, time.Minute)).RegisterRoutes)

	createUser := func(t *testing.T) users.User {
		t.Helper()
		username := strings.ToLower(randomToken(16))
		user, err := accounts.Create(ctx, users.User{
			Model: basemodel.Model{Base: basemodel.NewAudit(basemodel.SystemUsername)}, Username: username,
			Email: username + "@example.invalid", FullName: "Refresh test",
			Role: rbac.RoleDriver, PasswordHash: "test fixture",
		})
		if err != nil {
			t.Fatal("create test user")
		}
		t.Cleanup(func() {
			if _, err := pool.Exec(ctx, "DELETE FROM refresh_tokens WHERE user_code = $1", user.Code); err != nil {
				t.Error("delete test refresh tokens")
			}
			if _, err := pool.Exec(ctx, "DELETE FROM users WHERE code = $1", user.Code); err != nil {
				t.Error("delete test user")
			}
		})
		return user
	}
	createToken := func(t *testing.T, code, family string, expiresAt time.Time) string {
		t.Helper()
		raw := randomToken(32)
		err := (refreshQueries{db: pool}).insertRefreshSession(ctx, code, refreshSession{
			Base:      basemodel.NewAudit(basemodel.SystemUsername),
			TokenHash: hashRefreshToken(raw), FamilyCode: family, ExpiresAt: expiresAt,
		})
		if err != nil {
			t.Fatal("insert test refresh token")
		}
		return raw
	}
	assertFamily := func(t *testing.T, family string, total, active int) {
		t.Helper()
		var gotTotal, gotActive int
		err := pool.QueryRow(ctx, `
			SELECT count(*), count(*) FILTER (WHERE revoked_at IS NULL)
			FROM refresh_tokens WHERE family_code = $1`, family).Scan(&gotTotal, &gotActive)
		if err != nil || gotTotal != total || gotActive != active {
			t.Fatalf("family has %d tokens and %d unrevoked, want %d and %d (query error: %v)", gotTotal, gotActive, total, active, err)
		}
	}
	assertRevokeAudit := func(t *testing.T, raw, username string) {
		t.Helper()
		var actor string
		var created, updated, revoked time.Time
		err := pool.QueryRow(ctx, `
			SELECT updated_by, created_at, updated_at, revoked_at
			FROM refresh_tokens WHERE token_hash = $1`, hashRefreshToken(raw)).Scan(&actor, &created, &updated, &revoked)
		if err != nil || actor != username || !updated.Equal(revoked) || updated.Before(created) {
			t.Fatalf("revocation audit actor %q, want %q, created %s, updated %s, revoked %s (query error: %v)",
				actor, username, created.UTC(), updated.UTC(), revoked.UTC(), err)
		}
	}
	post := func(path, cookie, bearer string) *httptest.ResponseRecorder {
		r := httptest.NewRequestWithContext(ctx, http.MethodPost, "/api/v1/auth/"+path, nil)
		if cookie != "" {
			r.AddCookie(&http.Cookie{Name: "refresh_token", Value: cookie})
		}
		if bearer != "" {
			r.Header.Set("Authorization", "Bearer "+bearer)
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		return w
	}

	t.Run("rotation and reuse", func(t *testing.T) {
		user := createUser(t)
		family, separate := randomToken(16), randomToken(16)
		first := createToken(t, user.Code, family, time.Now().UTC().Add(time.Hour))
		createToken(t, user.Code, separate, time.Now().UTC().Add(time.Hour))
		w := post("refresh", first, "")
		if w.Code != http.StatusOK {
			t.Fatalf("rotation status = %d", w.Code)
		}
		cookies := checkSessionCookies(t, w, false)
		next := cookies["refresh_token"].Value
		if next == "" || next == first {
			t.Fatal("rotation did not replace the refresh token")
		}
		var payload struct {
			Data LoginResult `json:"data"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &payload); err != nil {
			t.Fatal("decode refresh result")
		}
		code, username, role, err := service.ParseAccessToken(payload.Data.AccessToken)
		if err != nil || code != user.Code || username != user.Username || role != user.Role ||
			payload.Data.User.Code != user.Code || payload.Data.User.Username != user.Username {
			t.Fatal("rotation did not issue an access token for the session owner")
		}
		var expiresAt time.Time
		var createdBy, updatedBy string
		err = pool.QueryRow(ctx, `
			SELECT expires_at, created_by, updated_by FROM refresh_tokens
			WHERE user_code = $1 AND family_code = $2 AND token_hash = $3 AND revoked_at IS NULL`,
			user.Code, family, hashRefreshToken(next)).Scan(&expiresAt, &createdBy, &updatedBy)
		if err != nil || time.Until(expiresAt) < 23*time.Hour || createdBy != user.Username || updatedBy != user.Username {
			t.Fatal("replacement token did not keep the family, receive a fresh TTL, or use the account's username")
		}
		assertFamily(t, family, 2, 1)
		assertRevokeAudit(t, first, user.Username)

		reuse := post("refresh", first, "")
		if reuse.Code != http.StatusUnauthorized {
			t.Fatalf("reuse status = %d", reuse.Code)
		}
		checkSessionCookies(t, reuse, true)
		assertFamily(t, family, 2, 0)
		assertFamily(t, separate, 1, 1)
		assertRevokeAudit(t, next, user.Username)
		if log := logs.String(); !strings.Contains(log, `"level":"WARN"`) ||
			!strings.Contains(log, `"user_code":"`+user.Code+`"`) ||
			strings.Contains(log, first) || strings.Contains(log, next) ||
			strings.Contains(log, hashRefreshToken(first)) || strings.Contains(log, hashRefreshToken(next)) {
			t.Fatal("reuse warning should include only the account identifier")
		}
	})

	t.Run("expired or missing", func(t *testing.T) {
		user := createUser(t)
		family := randomToken(16)
		expired := createToken(t, user.Code, family, time.Now().UTC().Add(-time.Minute))
		for _, raw := range []string{expired, randomToken(32), ""} {
			w := post("refresh", raw, "")
			if w.Code != http.StatusUnauthorized {
				t.Fatalf("invalid refresh status = %d", w.Code)
			}
			checkSessionCookies(t, w, true)
		}
		assertFamily(t, family, 1, 1)
	})

	t.Run("ambiguous refresh cookie", func(t *testing.T) {
		user := createUser(t)
		family := randomToken(16)
		raw := createToken(t, user.Code, family, time.Now().UTC().Add(time.Hour))
		r := httptest.NewRequestWithContext(ctx, http.MethodPost, "/api/v1/auth/refresh", nil)
		r.AddCookie(&http.Cookie{Name: "refresh_token", Value: raw})
		r.AddCookie(&http.Cookie{Name: "refresh_token", Value: randomToken(32)})
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("ambiguous cookie status = %d, want 401", w.Code)
		}
		checkSessionCookies(t, w, true)
		assertFamily(t, family, 1, 1)
	})

	t.Run("missing user", func(t *testing.T) {
		family := randomToken(16)
		code := "USR-" + strconv.FormatInt(time.Now().UTC().UnixNano(), 10)
		raw := createToken(t, code, family, time.Now().UTC().Add(time.Hour))
		t.Cleanup(func() {
			if _, err := pool.Exec(ctx, "DELETE FROM refresh_tokens WHERE user_code = $1", code); err != nil {
				t.Error("delete orphan test refresh token")
			}
		})
		w := post("refresh", raw, "")
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("missing user's refresh status = %d", w.Code)
		}
		checkSessionCookies(t, w, true)
		assertFamily(t, family, 1, 1)
		if _, err := pool.Exec(ctx, `
			UPDATE refresh_tokens
			SET created_at = statement_timestamp() + interval '1 minute',
			    updated_at = statement_timestamp() + interval '1 minute'
			WHERE token_hash = $1`, hashRefreshToken(raw)); err != nil {
			t.Fatal("simulate a refresh token written by a host clock ahead of PostgreSQL")
		}
		if w := post("logout", raw, ""); w.Code != http.StatusNoContent {
			t.Fatalf("orphaned token logout status = %d", w.Code)
		}
		assertRevokeAudit(t, raw, basemodel.SystemUsername)
	})

	t.Run("failed replacement rolls back revocation", func(t *testing.T) {
		user := createUser(t)
		family := randomToken(16)
		raw := createToken(t, user.Code, family, time.Now().UTC().Add(time.Hour))
		failingService := *service
		failingService.sessions = failingRotationStore{sessions}
		if _, err := failingService.Refresh(ctx, raw); !errors.Is(err, errRotation) {
			t.Fatalf("refresh returned %v, want replacement failure", err)
		}
		assertFamily(t, family, 1, 1)
		if w := post("refresh", raw, ""); w.Code != http.StatusOK {
			t.Fatalf("rolled-back token could not be refreshed, status = %d", w.Code)
		}
	})

	t.Run("concurrent refresh", func(t *testing.T) {
		user := createUser(t)
		family := randomToken(16)
		raw := createToken(t, user.Code, family, time.Now().UTC().Add(time.Hour))
		start := make(chan struct{})
		results := make(chan int, 2)
		for range 2 {
			go func() {
				<-start
				results <- post("refresh", raw, "").Code
			}()
		}
		close(start)
		first, second := <-results, <-results
		if first > second {
			first, second = second, first
		}
		if first != http.StatusOK || second != http.StatusUnauthorized {
			t.Fatalf("concurrent refresh statuses = %d and %d", first, second)
		}
		assertFamily(t, family, 2, 0)
	})

	t.Run("user deactivation", func(t *testing.T) {
		user := createUser(t)
		operator := createUser(t)
		if _, err := pool.Exec(ctx, "UPDATE users SET role = $1 WHERE code = $2", rbac.RoleAdmin, operator.Code); err != nil {
			t.Fatal("give test operator the admin role")
		}
		firstFamily, secondFamily := randomToken(16), randomToken(16)
		raw := createToken(t, user.Code, firstFamily, time.Now().UTC().Add(time.Hour))
		createToken(t, user.Code, secondFamily, time.Now().UTC().Add(time.Hour))
		actorCtx := middleware.WithAuthUser(ctx, middleware.AuthUser{Code: operator.Code, Username: operator.Username, Role: rbac.RoleAdmin})
		user, err := users.NewService(accounts, users.PendingCarrierChecker{}).SetActive(actorCtx, user.Code, false)
		if err != nil || user.IsActive || user.UpdatedBy == nil || *user.UpdatedBy != operator.Username {
			t.Fatal("deactivate user")
		}
		var auditCount int
		err = pool.QueryRow(ctx, "SELECT count(*) FROM refresh_tokens WHERE user_code = $1 AND updated_by = $2", user.Code, operator.Username).Scan(&auditCount)
		if err != nil || auditCount != 2 {
			t.Fatal("revocation did not use the acting username")
		}
		assertFamily(t, firstFamily, 1, 0)
		assertFamily(t, secondFamily, 1, 0)
		assertRevokeAudit(t, raw, operator.Username)
		w := post("refresh", raw, "")
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("inactive user's refresh status = %d", w.Code)
		}
		checkSessionCookies(t, w, true)
		unrevoked := createToken(t, user.Code, firstFamily, time.Now().UTC().Add(time.Hour))
		w = post("refresh", unrevoked, "")
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("inactive user with unrevoked token returned %d", w.Code)
		}
		checkSessionCookies(t, w, true)
		systemCtx := basemodel.WithActor(ctx, basemodel.SystemUsername)
		if _, err := users.NewService(accounts, users.PendingCarrierChecker{}).SetActive(systemCtx, user.Code, false); err != nil {
			t.Fatal("system deactivation failed")
		}
		assertRevokeAudit(t, unrevoked, basemodel.SystemUsername)
	})

	t.Run("logout and logout all", func(t *testing.T) {
		user := createUser(t)
		firstFamily, secondFamily := randomToken(16), randomToken(16)
		first := createToken(t, user.Code, firstFamily, time.Now().UTC().Add(time.Hour))
		createToken(t, user.Code, secondFamily, time.Now().UTC().Add(time.Hour))
		expired, err := service.issueSession(profile(user), "", time.Now().UTC().Add(-time.Hour))
		if err != nil {
			t.Fatal("sign expired test access token")
		}
		w := post("logout", first, expired.AccessToken)
		if w.Code != http.StatusNoContent || w.Body.Len() != 0 {
			t.Fatalf("logout status = %d", w.Code)
		}
		checkSessionCookies(t, w, true)
		assertFamily(t, firstFamily, 1, 0)
		assertFamily(t, secondFamily, 1, 1)
		assertRevokeAudit(t, first, user.Username)

		if w := post("logout-all", "", expired.AccessToken); w.Code != http.StatusUnauthorized {
			t.Fatalf("logout all accepted expired access token with status %d", w.Code)
		}
		active, err := service.issueSession(profile(user), "", time.Now().UTC())
		if err != nil {
			t.Fatal("sign test access token")
		}
		w = post("logout-all", "", active.AccessToken)
		if w.Code != http.StatusNoContent {
			t.Fatalf("logout all status = %d", w.Code)
		}
		checkSessionCookies(t, w, true)
		assertFamily(t, secondFamily, 1, 0)
		var updatedBy string
		err = pool.QueryRow(ctx, "SELECT updated_by FROM refresh_tokens WHERE family_code = $1", secondFamily).Scan(&updatedBy)
		if err != nil || updatedBy != user.Username {
			t.Fatal("logout-all audit did not use the authenticated username")
		}
	})

	t.Run("failed revocation rolls back deactivation", func(t *testing.T) {
		user := createUser(t)
		failing := users.NewRepository(pool, failingRevoker{})
		systemCtx := basemodel.WithActor(ctx, basemodel.SystemUsername)
		_, err := users.NewService(failing, users.PendingCarrierChecker{}).SetActive(systemCtx, user.Code, false)
		if !errors.Is(err, errRevocation) {
			t.Fatalf("SetActive returned %v, want revocation failure", err)
		}
		current, err := accounts.GetByCode(ctx, user.Code)
		if err != nil || !current.IsActive {
			t.Fatal("deactivation committed despite failed revocation")
		}
	})
}

var errRevocation = errors.New("test revocation failure")
var errRotation = errors.New("test refresh replacement failure")

type failingRotationStore struct{ *Repository }

func (s failingRotationStore) withRefreshTransaction(ctx context.Context, run func(refreshTransaction) error) error {
	return s.Repository.withRefreshTransaction(ctx, func(tx refreshTransaction) error {
		return run(failingRotationTransaction{tx})
	})
}

type failingRotationTransaction struct{ refreshTransaction }

func (failingRotationTransaction) insertRefreshSession(context.Context, string, refreshSession) error {
	return errRotation
}

type failingRevoker struct{}

func (failingRevoker) RevokeUserRefreshTokens(context.Context, pgx.Tx, string) error {
	return errRevocation
}

func checkSessionCookies(t *testing.T, w *httptest.ResponseRecorder, cleared bool) map[string]*http.Cookie {
	t.Helper()
	result := w.Result()
	defer func() {
		if err := result.Body.Close(); err != nil {
			t.Error("close test response:", err)
		}
	}()
	cookies := make(map[string]*http.Cookie)
	for _, cookie := range result.Cookies() {
		cookies[cookie.Name] = cookie
	}
	refresh, hint := cookies["refresh_token"], cookies["session_hint"]
	if refresh == nil || hint == nil ||
		refresh.Path != "/api/v1/auth" || hint.Path != "/" || !refresh.HttpOnly || hint.HttpOnly ||
		!refresh.Secure || !hint.Secure ||
		refresh.SameSite != http.SameSiteLaxMode || hint.SameSite != http.SameSiteLaxMode {
		t.Fatal("invalid refresh or session hint cookie attributes")
	}
	if cleared {
		if refresh.MaxAge != -1 || hint.MaxAge != -1 || refresh.Value != "" || hint.Value != "" {
			t.Fatal("both session cookies should be cleared")
		}
	} else if refresh.MaxAge != 86400 || hint.MaxAge != 86400 || hint.Value != "1" {
		t.Fatal("incorrect session cookie TTL or hint")
	}
	return cookies
}
