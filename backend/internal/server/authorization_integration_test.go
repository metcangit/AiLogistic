package server

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"logistics/internal/database"
	"logistics/internal/middleware"
	"logistics/internal/modules/addresses"
	"logistics/internal/modules/auth"
	"logistics/internal/modules/locations"
	"logistics/internal/modules/statuses"
	"logistics/internal/modules/userbranches"
	"logistics/internal/modules/users"
	"logistics/internal/ratelimit"
	"logistics/internal/rbac"
)

// SERVER_TEST_DATABASE_URL must point to a disposable, migrated PostgreSQL database.
func TestAuthorizationPostgres(t *testing.T) {
	url := os.Getenv("SERVER_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("set SERVER_TEST_DATABASE_URL to run the mounted API and integrity tests")
	}
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	pool, err := database.Open(ctx, url)
	if err != nil {
		t.Fatal("connect to server test database")
	}
	t.Cleanup(pool.Close)

	domain := strconv.FormatInt(time.Now().UTC().UnixNano(), 36) + ".invalid"
	const password = "integration-password-1"
	passwordHash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	if err != nil {
		t.Fatal("create fixture password")
	}
	var cityCode string
	if err := pool.QueryRow(ctx, "INSERT INTO cities (name, state) VALUES ($1, 'Test state') RETURNING code",
		"Authorization "+domain).Scan(&cityCode); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		deadline, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		usersInFixture := "SELECT code FROM users WHERE split_part(email, '@', 2) = $1"
		for _, step := range []struct{ sql, value string }{
			{"DELETE FROM user_branches WHERE user_code IN (" + usersInFixture + ")", domain},
			{"DELETE FROM refresh_tokens WHERE user_code IN (" + usersInFixture + ")", domain},
			{"DELETE FROM users WHERE split_part(email, '@', 2) = $1", domain},
			{"DELETE FROM branches WHERE city_code = $1", cityCode},
			{"DELETE FROM addresses WHERE city_code = $1", cityCode},
			{"DELETE FROM cities WHERE code = $1", cityCode},
		} {
			if _, err := pool.Exec(deadline, step.sql, step.value); err != nil {
				t.Error("clean up server test fixture:", err)
			}
		}
	})
	seedUser := func(label, role string) string {
		t.Helper()
		var code string
		err := pool.QueryRow(ctx, `
			INSERT INTO users (username, email, password_hash, full_name, role, city_code, created_by, updated_by)
			VALUES ($1, $2, $3, $4, $5, $6, 'system', 'system') RETURNING code`,
			label+"-"+strings.TrimSuffix(domain, ".invalid"), label+"@"+domain, string(passwordHash), label, role, cityCode).Scan(&code)
		if err != nil {
			t.Fatal("seed user", label)
		}
		return code
	}
	adminCode := seedUser("admin", rbac.RoleAdmin)
	managerCode := seedUser("manager", rbac.RoleManager)
	driverCode := seedUser("driver", rbac.RoleDriver)
	insiderCode := seedUser("insider", rbac.RoleDriver)
	seedBranch := func(name string) string {
		t.Helper()
		var code string
		if err := pool.QueryRow(ctx, "INSERT INTO branches (name, city_code) VALUES ($1, $2) RETURNING code", name, cityCode).Scan(&code); err != nil {
			t.Fatal(err)
		}
		return code
	}
	west, east, north := seedBranch("West"), seedBranch("East"), seedBranch("North")
	_, err = pool.Exec(ctx, `
		INSERT INTO user_branches (user_code, branch_code, is_default) VALUES ($1, $4, true), ($2, $5, true), ($3, $4, true)`,
		managerCode, driverCode, insiderCode, west, east)
	if err != nil {
		t.Fatal(err)
	}

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	sessions := auth.NewRepository(pool)
	accounts := users.NewRepository(pool, sessions)
	userService := users.NewService(accounts, users.PendingCarrierChecker{})
	locationService := locations.NewService(locations.NewRepository(pool))
	addressService := addresses.NewService(addresses.NewRepository(pool), locationService)
	locationService.SetAddressChecker(addressService)
	assignmentService := userbranches.NewService(userbranches.NewRepository(pool), userService, locationService)
	authService, err := auth.NewService(accounts, sessions, "authorization-test-signing-key-only", 15*time.Minute, 24*time.Hour, logger, assignmentService)
	if err != nil {
		t.Fatal(err)
	}
	authenticate := middleware.Auth(authService.AuthenticateAccessToken)
	branch := middleware.Branch(assignmentService.ResolveActiveBranch)
	protected := func(next http.Handler) http.Handler { return authenticate(branch(next)) }
	statusService := statuses.NewService(statuses.NewRepository(pool))
	router := NewRouter(logger, []string{"http://localhost:3000"}, auth.NewHandler(authService, logger, false, ratelimit.NewMemory(5, time.Minute)),
		users.NewHandler(userService, logger, protected), locations.NewHandler(locationService, logger, protected),
		userbranches.NewHandler(assignmentService, logger, protected), addresses.NewHandler(addressService, logger, protected),
		statuses.NewHandler(statusService, logger, protected))

	request := func(t *testing.T, method, path, token, body, remote string, want int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequestWithContext(ctx, method, "/api/v1"+path, strings.NewReader(body))
		r.RemoteAddr = remote
		if body != "" {
			r.Header.Set("Content-Type", "application/json")
		}
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s status = %d, want %d", method, path, w.Code, want)
		}
		return w
	}
	login := func(t *testing.T, label string) string {
		t.Helper()
		w := request(t, http.MethodPost, "/auth/login", "",
			fmt.Sprintf(`{"email":%q,"password":%q}`, label+"@"+domain, password), "192.0.2.1:1234", http.StatusOK)
		var body struct {
			Data struct {
				AccessToken string `json:"access_token"`
			}
		}
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || body.Data.AccessToken == "" {
			t.Fatal("missing fixture access token")
		}
		return body.Data.AccessToken
	}
	admin, manager, driver := login(t, "admin"), login(t, "manager"), login(t, "driver")
	const remote = "192.0.2.1:1234"
	adminBody := fmt.Sprintf(`{"username":%q,"email":%q,"password":%q,"full_name":"Second Admin","role":"admin"}`,
		"second-"+strings.TrimSuffix(domain, ".invalid"), "second@"+domain, password)

	t.Run("addresses CRUD, permissions and branch consistency", func(t *testing.T) {
		request(t, http.MethodGet, "/addresses", "", "", remote, http.StatusUnauthorized)
		request(t, http.MethodGet, "/addresses", driver, "", remote, http.StatusForbidden)
		request(t, http.MethodPost, "/addresses", manager, `{"cityCode":"CTY-999999999999"}`, remote, http.StatusBadRequest)
		request(t, http.MethodPost, "/addresses", manager, fmt.Sprintf(`{"cityCode":%q,"latitude":90.01}`, cityCode), remote, http.StatusBadRequest)
		w := request(t, http.MethodPost, "/addresses", manager,
			fmt.Sprintf(`{"cityCode":%q,"line1":"24 Main Road","latitude":19.076,"longitude":72.8777}`, cityCode), remote, http.StatusCreated)
		var body struct {
			Data struct {
				Code      string `json:"code"`
				CityCode  string `json:"cityCode"`
				CreatedBy string `json:"createdBy"`
				ID        string `json:"id"`
			}
		}
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(body.Data.Code, "ADR-") || body.Data.CityCode != cityCode ||
			body.Data.CreatedBy != "manager-"+strings.TrimSuffix(domain, ".invalid") || body.Data.ID != "" {
			t.Fatalf("unexpected address response: %s", w.Body)
		}
		path := "/addresses/" + body.Data.Code
		request(t, http.MethodGet, "/addresses", manager, "", remote, http.StatusOK)
		request(t, http.MethodGet, path, manager, "", remote, http.StatusOK)
		request(t, http.MethodPatch, path, manager, `{"line2":"Floor 2"}`, remote, http.StatusOK)
		request(t, http.MethodPatch, "/branches/"+west, manager,
			fmt.Sprintf(`{"city_code":"CTY-999999999999","addressCode":%q}`, body.Data.Code), remote, http.StatusBadRequest)
		request(t, http.MethodPatch, "/branches/"+west, manager,
			fmt.Sprintf(`{"addressCode":%q}`, body.Data.Code), remote, http.StatusOK)
		request(t, http.MethodPost, "/branches", admin,
			fmt.Sprintf(`{"name":"Derived city","addressCode":%q}`, body.Data.Code), remote, http.StatusCreated)
		request(t, http.MethodPatch, path, manager, `{"isActive":false}`, remote, http.StatusOK)
		request(t, http.MethodPatch, "/branches/"+east, manager,
			fmt.Sprintf(`{"addressCode":%q}`, body.Data.Code), remote, http.StatusBadRequest)
		request(t, http.MethodPatch, "/branches/"+west, manager, `{"addressCode":null}`, remote, http.StatusOK)
	})

	t.Run("vendor role and pending carrier checker", func(t *testing.T) {
		body := fmt.Sprintf(`{"username":%q,"email":%q,"password":%q,"full_name":"Vendor","role":"vendor"}`,
			"vendor-"+strings.TrimSuffix(domain, ".invalid"), "vendor@"+domain, password)
		request(t, http.MethodPost, "/users", manager, body, remote, http.StatusCreated)
		login(t, "vendor")
		request(t, http.MethodPatch, "/users/"+driverCode, manager,
			`{"carrierCode":"CAR-000001"}`, remote, http.StatusBadRequest)
		var vendorCode string
		if err := pool.QueryRow(ctx, "SELECT code FROM users WHERE email = $1", "vendor@"+domain).Scan(&vendorCode); err != nil {
			t.Fatal(err)
		}
		request(t, http.MethodPatch, "/users/"+vendorCode, manager,
			`{"carrierCode":"CAR-000001"}`, remote, http.StatusBadRequest)
	})

	t.Run("route permissions and account policy", func(t *testing.T) {
		for _, path := range []string{"/users", "/cities", "/users/" + driverCode + "/branches"} {
			request(t, http.MethodGet, path, "", "", remote, http.StatusUnauthorized)
		}
		request(t, http.MethodPost, "/users", driver, adminBody, remote, http.StatusForbidden)
		request(t, http.MethodPost, "/users", manager, adminBody, remote, http.StatusForbidden)
		request(t, http.MethodPost, "/users", admin, adminBody, remote, http.StatusCreated)
		request(t, http.MethodPatch, "/users/"+adminCode, manager, `{"full_name":"Changed"}`, remote, http.StatusForbidden)
		request(t, http.MethodPatch, "/users/"+driverCode, manager, `{"role":"admin"}`, remote, http.StatusForbidden)
		request(t, http.MethodPatch, "/users/"+managerCode, manager, `{"is_active":false}`, remote, http.StatusForbidden)
		request(t, http.MethodPatch, "/users/"+adminCode, admin, `{"role":"manager"}`, remote, http.StatusForbidden)
		request(t, http.MethodPatch, "/users/"+managerCode, manager, `{"full_name":"Allowed self update"}`, remote, http.StatusOK)
	})

	t.Run("branch management scope", func(t *testing.T) {
		outside := "/users/" + driverCode + "/branches"
		inside := "/users/" + insiderCode + "/branches"
		request(t, http.MethodPost, outside, manager, fmt.Sprintf(`{"branchCode":%q}`, north), remote, http.StatusForbidden)
		request(t, http.MethodPut, outside+"/default", manager, fmt.Sprintf(`{"branchCode":%q}`, east), remote, http.StatusForbidden)
		request(t, http.MethodDelete, outside+"/"+east, manager, "", remote, http.StatusForbidden)
		request(t, http.MethodPost, inside, manager, fmt.Sprintf(`{"branchCode":%q}`, north), remote, http.StatusCreated)
		request(t, http.MethodPost, outside, admin, fmt.Sprintf(`{"branchCode":%q}`, north), remote, http.StatusCreated)
	})

	t.Run("sixth login attempt is limited", func(t *testing.T) {
		start := make(chan struct{})
		results := make(chan *httptest.ResponseRecorder, 6)
		for attempt := 1; attempt <= 6; attempt++ {
			email := "driver@" + domain
			if attempt%2 == 0 {
				email = " " + strings.ToUpper(email) + " "
			}
			body := fmt.Sprintf(`{"email":%q,"password":"wrong-password"}`, email)
			go func() {
				<-start
				r := httptest.NewRequestWithContext(ctx, http.MethodPost, "/api/v1/auth/login", strings.NewReader(body))
				r.RemoteAddr = fmt.Sprintf("192.0.2.5:%d", 1000+attempt)
				r.Header.Set("Content-Type", "application/json")
				w := httptest.NewRecorder()
				router.ServeHTTP(w, r)
				results <- w
			}()
		}
		close(start)
		var limited int
		for range 6 {
			w := <-results
			switch w.Code {
			case http.StatusUnauthorized:
			case http.StatusTooManyRequests:
				limited++
				if !regexp.MustCompile(`^[1-9][0-9]*$`).MatchString(w.Header().Get("Retry-After")) {
					t.Error("expected Retry-After in seconds")
				}
			default:
				t.Errorf("unexpected login status %d", w.Code)
			}
		}
		if limited != 1 {
			t.Fatalf("expected exactly one throttled request, got %d", limited)
		}
		request(t, http.MethodPost, "/auth/login", "", fmt.Sprintf(`{"email":%q,"password":"wrong-password"}`, "driver@"+domain),
			"192.0.2.6:1001", http.StatusUnauthorized)
		request(t, http.MethodPost, "/auth/login", "", fmt.Sprintf(`{"email":%q,"password":"wrong-password"}`, "manager@"+domain),
			"192.0.2.5:1001", http.StatusUnauthorized)
	})

	t.Run("browser writes and request IDs", func(t *testing.T) {
		for _, test := range []struct {
			path, origin, contentType string
			status                    int
		}{
			{"/auth/login", "http://localhost:3000", "text/plain", http.StatusUnsupportedMediaType},
			{"/auth/login", "https://untrusted.example", "application/json", http.StatusForbidden},
			{"/auth/refresh", "https://untrusted.example", "", http.StatusForbidden},
			{"/auth/logout", "https://untrusted.example", "", http.StatusForbidden},
			{"/auth/logout", "http://localhost:3000", "", http.StatusNoContent},
		} {
			r := httptest.NewRequestWithContext(ctx, http.MethodPost, "/api/v1"+test.path, strings.NewReader("{}"))
			r.Header.Set("Origin", test.origin)
			r.Header.Set("Sec-Fetch-Site", "cross-site")
			r.Header.Set("Content-Type", test.contentType)
			r.Header.Set("X-Request-ID", "caller-chosen-value")
			w := httptest.NewRecorder()
			router.ServeHTTP(w, r)
			if id := w.Header().Get("X-Request-ID"); id == "" || id == "caller-chosen-value" {
				t.Fatal("server did not replace the incoming request ID")
			}
			if w.Code != test.status {
				t.Errorf("%s status = %d, want %d", test.path, w.Code, test.status)
			}
		}
	})

	t.Run("validation rejects out-of-domain inputs", func(t *testing.T) {
		request(t, http.MethodPatch, "/users/"+driverCode, admin, `{"full_name":"Valid","role":null}`, remote, http.StatusBadRequest)
		request(t, http.MethodPatch, "/users/"+driverCode, admin, `{"full_name":"of\u0000ficer"}`, remote, http.StatusBadRequest)
		request(t, http.MethodPost, "/branches", admin, fmt.Sprintf(`{"city_code":%q,"contact_email":"invalid"}`, cityCode), remote, http.StatusBadRequest)
	})

	t.Run("stale tokens and spoofed branch selectors", func(t *testing.T) {
		r := httptest.NewRequestWithContext(ctx, http.MethodGet, "/api/v1/branches", nil)
		r.Header.Set("Authorization", "Bearer "+driver)
		r.Header.Set(middleware.BranchCodeHeader, west)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		if w.Code != http.StatusForbidden {
			t.Fatalf("unassigned branch header status = %d, want 403", w.Code)
		}
		if _, err := pool.Exec(ctx, "UPDATE users SET role = $1 WHERE code = $2", rbac.RoleDriver, managerCode); err != nil {
			t.Fatal("demote fixture manager")
		}
		request(t, http.MethodGet, "/cities", manager, "", remote, http.StatusUnauthorized)
		if _, err := pool.Exec(ctx, "UPDATE users SET is_active = false WHERE code = $1", driverCode); err != nil {
			t.Fatal("deactivate fixture driver")
		}
		request(t, http.MethodGet, "/branches", driver, "", remote, http.StatusUnauthorized)
	})

	t.Run("every integrity query returns zero rows", func(t *testing.T) {
		script, err := os.ReadFile("../../../docs/integrity-checks.sql")
		if err != nil {
			t.Fatal(err)
		}
		conn, err := pool.Acquire(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Release()
		results, err := conn.Conn().PgConn().Exec(ctx, string(script)).ReadAll()
		if err != nil || len(results) == 0 {
			t.Fatalf("integrity script returned %d results and error %v", len(results), err)
		}
		for i, result := range results {
			if result.Err != nil || !result.CommandTag.Select() || len(result.Rows) != 0 {
				t.Errorf("integrity query %d returned %s, %d rows, error %v", i+1, result.CommandTag, len(result.Rows), result.Err)
			}
		}
	})
}
