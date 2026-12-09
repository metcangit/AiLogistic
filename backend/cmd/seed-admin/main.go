package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5"

	"logistics/internal/database"
	"logistics/internal/modules/auth"
	"logistics/internal/modules/users"
	"logistics/internal/rbac"
	"logistics/internal/shared/basemodel"
	apperrors "logistics/internal/shared/errors"
	"logistics/internal/shared/logging"
)

func main() {
	os.Exit(run())
}

func run() int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	logger := logging.NewJSON(os.Stdout)
	created, err := seedAdmin(ctx)
	if err != nil {
		logger.Error("admin seed failed", "error", err)
		return 1
	}
	if created {
		logger.Info("admin created")
	} else {
		logger.Info("admin seed skipped because the configured email exists")
	}
	return 0
}

func seedAdmin(ctx context.Context) (bool, error) {
	email := strings.ToLower(strings.TrimSpace(os.Getenv("ADMIN_EMAIL")))
	if email == "" {
		return false, errors.New("ADMIN_EMAIL is required")
	}
	databaseURL := os.Getenv("DATABASE_URL")
	if strings.TrimSpace(databaseURL) == "" {
		return false, errors.New("DATABASE_URL is required")
	}
	pool, err := database.Open(ctx, databaseURL)
	if err != nil {
		return false, errors.New("PostgreSQL startup check failed")
	}
	defer pool.Close()

	repo := users.NewRepository(pool, auth.NewRepository(pool))
	if _, err := repo.GetByEmail(ctx, email); err == nil {
		return false, nil
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return false, errors.New("could not check whether the admin email exists")
	}
	password := os.Getenv("ADMIN_PASSWORD")
	if password == "" {
		return false, errors.New("ADMIN_PASSWORD is required to create an admin")
	}
	username := os.Getenv("ADMIN_USERNAME")
	if username == "" {
		return false, errors.New("ADMIN_USERNAME is required to create an admin")
	}
	_, err = users.NewService(repo, users.PendingCarrierChecker{}).Create(basemodel.WithActor(ctx, basemodel.SystemUsername), users.CreateUserInput{
		Email: email, Username: username, Password: password, FullName: "Administrator", Role: rbac.RoleAdmin,
	})
	switch {
	case err == nil:
		return true, nil
	case errors.Is(err, apperrors.ErrValidation):
		return false, fmt.Errorf("invalid admin settings: %w", err)
	case errors.Is(err, apperrors.ErrConflict):
		if _, lookupErr := repo.GetByEmail(ctx, email); lookupErr == nil {
			return false, nil
		}
	}
	return false, errors.New("could not create the admin user")
}
