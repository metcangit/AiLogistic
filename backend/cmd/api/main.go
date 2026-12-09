package main

import (
	"context"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"logistics/internal/config"
	"logistics/internal/database"
	"logistics/internal/middleware"
	"logistics/internal/modules/auth"
	"logistics/internal/modules/locations"
	"logistics/internal/modules/userbranches"
	"logistics/internal/modules/users"
	"logistics/internal/ratelimit"
	"logistics/internal/server"
	"logistics/internal/shared/logging"
)

func main() {
	os.Exit(run())
}

func run() int {
	logger := logging.NewJSON(os.Stdout)
	cfg, err := config.Load()
	if err != nil {
		logger.Error("invalid configuration", "error", err)
		return 1
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := database.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		logger.Error("PostgreSQL startup check failed", "setting", "DATABASE_URL")
		return 1
	}
	defer pool.Close()

	sessions := auth.NewRepository(pool)
	accounts := users.NewRepository(pool, sessions)
	usersService := users.NewService(accounts)
	locationsService := locations.NewService(locations.NewRepository(pool))
	assignments := userbranches.NewService(userbranches.NewRepository(pool), usersService, locationsService)
	authService, err := auth.NewService(accounts, sessions, cfg.JWTSecret, cfg.AccessTTL, cfg.RefreshTTL, logger, assignments)
	if err != nil {
		logger.Error("auth startup failed", "error", err)
		return 1
	}
	authHandler := auth.NewHandler(authService, logger, cfg.CookieSecure, ratelimit.NewMemory(5, time.Minute))
	authenticate := middleware.Auth(authService.AuthenticateAccessToken)
	selectBranch := middleware.Branch(assignments.ResolveActiveBranch)
	protected := func(next http.Handler) http.Handler { return authenticate(selectBranch(next)) }
	usersHandler := users.NewHandler(usersService, logger, protected)
	locationsHandler := locations.NewHandler(locationsService, logger, protected)
	assignmentsHandler := userbranches.NewHandler(assignments, logger, protected)
	if err := server.Run(ctx, cfg.Port, server.NewRouter(logger, cfg.CORSOrigins, authHandler, usersHandler, locationsHandler, assignmentsHandler), logger); err != nil {
		logger.Error("HTTP server failed", "error", err)
		return 1
	}
	return 0
}
