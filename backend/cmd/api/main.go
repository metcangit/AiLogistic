package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"logistics/internal/config"
	"logistics/internal/database"
	"logistics/internal/middleware"
	"logistics/internal/modules/addresses"
	"logistics/internal/modules/auth"
	"logistics/internal/modules/bidpriorities"
	"logistics/internal/modules/bookings"
	"logistics/internal/modules/fleet"
	"logistics/internal/modules/locations"
	"logistics/internal/modules/statuses"
	"logistics/internal/modules/userbranches"
	"logistics/internal/modules/users"
	"logistics/internal/modules/vehiclecapacities"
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
	// The carriers module is available, so vendor accounts must belong to an active carrier.
	fleetService := fleet.NewService(fleet.NewRepository(pool))
	usersService := users.NewService(accounts, fleetService)
	locationsService := locations.NewService(locations.NewRepository(pool))
	addressService := addresses.NewService(addresses.NewRepository(pool), locationsService)
	locationsService.SetAddressChecker(addressService)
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
	addressesHandler := addresses.NewHandler(addressService, logger, protected)
	statusesHandler := statuses.NewHandler(statuses.NewService(statuses.NewRepository(pool)), logger, protected)
	assignmentsHandler := userbranches.NewHandler(assignments, logger, protected)

	priorityService := bidpriorities.NewService(bidpriorities.NewRepository(pool))
	bookingService := bookings.NewService(bookings.NewRepository(pool), fleetService, locationsService, priorityService, bookings.Config{
		BidMode: cfg.Bid.BidMode, MaxBidResponses: cfg.Bid.MaxBidResponses,
		RequestExpiryMin: cfg.Bid.RequestExpiryMin, BidExpiryMin: cfg.Bid.BidExpiryMin, VehicleInfoHours: cfg.Bid.VehicleInfoHours,
	})
	priorityHandler := bidpriorities.NewHandler(priorityService, logger, protected)
	fleetHandler := fleet.NewHandler(fleetService, logger, protected)
	bookingHandler := bookings.NewHandler(bookingService, logger, protected, cfg.InternalSecret)
	capacityHandler := vehiclecapacities.NewHandler(
		vehiclecapacities.NewService(vehiclecapacities.NewRepository(pool), cfg.BusinessLocation), logger, protected)
	if cfg.Bid.ExpiryEvery > 0 {
		go runExpiry(ctx, bookingService, cfg.Bid.ExpiryEvery, logger)
	}

	if err := server.Run(ctx, cfg.Port, server.NewRouter(logger, cfg.CORSOrigins, authHandler, usersHandler, locationsHandler, assignmentsHandler, fleetHandler, bookingHandler, priorityHandler, addressesHandler, statusesHandler, capacityHandler), logger); err != nil {
		logger.Error("HTTP server failed", "error", err)
		return 1
	}
	return 0
}

// runExpiry closes bidding on requests whose deadline passed, once a minute by default.
func runExpiry(ctx context.Context, service *bookings.Service, every time.Duration, logger *slog.Logger) {
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			runCtx, cancel := context.WithTimeout(ctx, every)
			processed, err := service.Expire(runCtx)
			cancel()
			if err != nil {
				logger.ErrorContext(ctx, "booking expiry job failed", "error", err)
			} else if len(processed) > 0 {
				logger.InfoContext(ctx, "booking expiry job ran", "processed", len(processed))
			}
		}
	}
}
