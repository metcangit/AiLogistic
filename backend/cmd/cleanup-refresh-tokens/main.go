package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"logistics/internal/database"
	"logistics/internal/modules/auth"
	"logistics/internal/shared/basemodel"
)

func main() {
	os.Exit(run())
}

func run() int {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	databaseURL := os.Getenv("DATABASE_URL")
	if strings.TrimSpace(databaseURL) == "" {
		logger.Error("DATABASE_URL is required")
		return 1
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	pool, err := database.Open(ctx, databaseURL)
	if err != nil {
		logger.Error("PostgreSQL startup check failed")
		return 1
	}
	defer pool.Close()
	count, err := auth.NewRepository(pool).DeleteExpiredRefreshTokens(basemodel.WithActor(ctx, basemodel.SystemUsername))
	if err != nil {
		logger.Error("refresh token cleanup failed")
		return 1
	}
	logger.Info("expired refresh tokens deleted", "username", basemodel.SystemUsername, "count", count)
	return 0
}
