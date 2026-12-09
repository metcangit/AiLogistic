package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"logistics/internal/config"
	"logistics/internal/database"
	"logistics/internal/middleware"
	"logistics/internal/modules/auth"
	"logistics/internal/modules/locations"
	"logistics/internal/modules/users"
	"logistics/internal/server"
)

func main() {
	os.Exit(run())
}

func run() int {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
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
	authService, err := auth.NewService(users.NewRepository(pool, sessions), sessions, cfg.JWTSecret, cfg.AccessTTL, cfg.RefreshTTL, logger)
	if err != nil {
		logger.Error("auth startup failed", "error", err)
		return 1
	}
	authHandler := auth.NewHandler(authService, logger, cfg.CookieSecure)
	locationsService := locations.NewService(locations.NewRepository(pool))
	locationsHandler := locations.NewHandler(locationsService, logger, middleware.Auth(authService.ParseAccessToken))
	if err := server.Run(ctx, cfg.Port, server.NewRouter(logger, cfg.CORSOrigins, authHandler, locationsHandler), logger); err != nil {
		logger.Error("HTTP server failed", "error", err)
		return 1
	}
	return 0
}
