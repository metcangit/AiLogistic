package userbranches_test

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"logistics/internal/database"
	"logistics/internal/modules/auth"
	"logistics/internal/modules/locations"
	"logistics/internal/modules/userbranches"
	"logistics/internal/modules/users"
	"logistics/internal/shared/basemodel"
	apperrors "logistics/internal/shared/errors"
)

// The test database must be disposable and have the migrations applied.
func TestAssignmentsPostgres(t *testing.T) {
	url := os.Getenv("USERBRANCHES_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("set USERBRANCHES_TEST_DATABASE_URL to run PostgreSQL integration tests")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	ctx = basemodel.WithActor(ctx, basemodel.SystemUsername)
	pool, err := database.Open(ctx, url)
	if err != nil {
		t.Fatal("connect to test PostgreSQL")
	}
	t.Cleanup(pool.Close)

	accounts := users.NewService(users.NewRepository(pool, auth.NewRepository(pool)), users.PendingCarrierChecker{})
	places := locations.NewService(locations.NewRepository(pool))
	service := userbranches.NewService(userbranches.NewRepository(pool), accounts, places)
	var userCode, cityCode string
	if err := pool.QueryRow(ctx, `
		INSERT INTO users (username, email, password_hash, full_name, role)
		VALUES ('assignment-tester', 'assignment-tester@example.invalid', 'fixture', 'Test user', 'driver')
		RETURNING code`).Scan(&userCode); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, "INSERT INTO cities (name) VALUES ('Assigned City') RETURNING code").Scan(&cityCode); err != nil {
		t.Fatal(err)
	}
	addBranch := func(name string, active bool) string {
		t.Helper()
		var code string
		if err := pool.QueryRow(ctx, "INSERT INTO branches (name, city_code, is_active) VALUES ($1, $2, $3) RETURNING code",
			name, cityCode, active).Scan(&code); err != nil {
			t.Fatal(err)
		}
		return code
	}
	first, second, third, inactive := addBranch("First", true), addBranch("Second", true), addBranch("Third", true), addBranch("Inactive", false)
	t.Cleanup(func() {
		cleanupCtx, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		for _, query := range []struct {
			sql   string
			value string
		}{
			{"DELETE FROM user_branches WHERE user_code = $1", userCode},
			{"DELETE FROM branches WHERE city_code = $1", cityCode},
			{"DELETE FROM users WHERE code = $1", userCode},
			{"DELETE FROM cities WHERE code = $1", cityCode},
		} {
			if _, err := pool.Exec(cleanupCtx, query.sql, query.value); err != nil {
				t.Error(err)
			}
		}
	})
	assign := func(code string, isDefault bool) (userbranches.Assignment, error) {
		return service.AssignBranch(ctx, userCode, userbranches.AssignBranchInput{BranchCode: code, IsDefault: isDefault})
	}
	assertDefault := func(expected string) {
		t.Helper()
		var got string
		if err := pool.QueryRow(ctx, `
			SELECT COALESCE(max(branch_code), '') FROM user_branches WHERE user_code = $1 AND is_default`,
			userCode).Scan(&got); err != nil || got != expected {
			t.Fatalf("default = %q, want %q (error %v)", got, expected, err)
		}
	}

	if err := service.AssignCity(ctx, userCode, cityCode); err != nil {
		t.Fatal(err)
	}
	account, err := accounts.GetByCode(ctx, userCode)
	if err != nil || account.CityCode == nil || *account.CityCode != cityCode || account.UpdatedBy == nil || *account.UpdatedBy != basemodel.SystemUsername {
		t.Fatal("failed to persist city or acting username")
	}
	if a, err := assign(first, false); err != nil || !a.IsDefault || a.CreatedBy == nil || *a.CreatedBy != basemodel.SystemUsername {
		t.Fatalf("first assignment should be the audited default (error %v)", err)
	}
	if _, err := assign(inactive, false); !errors.Is(err, apperrors.ErrValidation) {
		t.Fatalf("inactive branch: expected validation error, got %v", err)
	}
	if a, err := assign(second, false); err != nil || a.IsDefault {
		t.Fatalf("second assignment changed the default (error %v)", err)
	}
	if _, err := assign(second, true); !errors.Is(err, apperrors.ErrConflict) {
		t.Fatalf("duplicate assignment: expected conflict, got %v", err)
	}
	assertDefault(first)
	if a, err := assign(third, true); err != nil || !a.IsDefault {
		t.Fatalf("requested default was not applied (error %v)", err)
	}
	assertDefault(third)
	if err := service.SwitchDefault(ctx, userCode, second); err != nil {
		t.Fatal(err)
	}
	assertDefault(second)
	if err := service.RemoveBranch(ctx, userCode, second); err != nil {
		t.Fatal(err)
	}
	assertDefault(first)

	start := make(chan struct{})
	results := make(chan error, 8)
	for i := range 8 {
		go func() {
			<-start
			target := []string{first, third}[i%2]
			results <- service.SwitchDefault(ctx, userCode, target)
		}()
	}
	close(start)
	for range 8 {
		if err := <-results; err != nil {
			t.Error(err)
		}
	}
	var count int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM user_branches WHERE user_code = $1 AND is_default", userCode).Scan(&count); err != nil || count != 1 {
		t.Fatalf("concurrent switches left %d defaults (error %v)", count, err)
	}
}
