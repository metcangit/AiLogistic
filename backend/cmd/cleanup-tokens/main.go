package main

import (
	"context"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"logistics/internal/database"
	"logistics/internal/modules/auth"
	"logistics/internal/shared/basemodel"
	"logistics/internal/shared/logging"
)

func main() {
	os.Exit(run())
}

func run() int {
	logger := logging.NewJSON(os.Stdout).With("username", basemodel.SystemUsername)
	databaseURL := os.Getenv("DATABASE_URL")
	if strings.TrimSpace(databaseURL) == "" {
		logger.Error("DATABASE_URL is required")
		return 1
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	ctx = basemodel.WithActor(ctx, basemodel.SystemUsername)
	pool, err := database.Open(ctx, databaseURL)
	if err != nil {
		logger.Error("PostgreSQL startup check failed")
		return 1
	}
	defer pool.Close()
	count, err := auth.NewRepository(pool).DeleteExpiredRefreshTokens(ctx)
	if err != nil {
		logger.Error("refresh token cleanup failed")
		return 1
	}
	logger.InfoContext(ctx, "expired refresh tokens deleted", "count", count)
	return 0
}
