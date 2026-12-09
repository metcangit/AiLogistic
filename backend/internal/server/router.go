package server

import (
	"context"
	"log/slog"
	"net/http"
	"slices"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"

	appmiddleware "logistics/internal/middleware"
	"logistics/internal/modules/addresses"
	"logistics/internal/modules/auth"
	"logistics/internal/modules/locations"
	"logistics/internal/modules/statuses"
	"logistics/internal/modules/userbranches"
	"logistics/internal/modules/users"
	apperrors "logistics/internal/shared/errors"
	"logistics/internal/shared/response"
)

// RouteRegistrar is a module handler that adds its endpoints under /api/v1.
type RouteRegistrar interface{ RegisterRoutes(chi.Router) }

func NewRouter(logger *slog.Logger, allowedOrigins []string, authHandler *auth.Handler, usersHandler *users.Handler, locationsHandler *locations.Handler, assignmentsHandler *userbranches.Handler, more ...RouteRegistrar) http.Handler {
	router := chi.NewRouter()
	router.Use(serverRequestID)
	router.Use(requestLogger(logger))
	router.Use(recoverer(logger))
	router.Use(cors.Handler(cors.Options{
		AllowOriginFunc: func(_ *http.Request, origin string) bool {
			return origin != "*" && slices.Contains(allowedOrigins, origin)
		},
		AllowedMethods:   []string{http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete, http.MethodOptions},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type", appmiddleware.BranchCodeHeader, "Idempotency-Key"},
		ExposedHeaders:   []string{middleware.RequestIDHeader, "Retry-After"},
		AllowCredentials: true,
	}))
	router.Use(appmiddleware.ProtectBrowserWrites(allowedOrigins))
	router.Use(requestDeadline)

	registerAPIDocs(router)
	router.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		response.JSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	router.Route("/api/v1", func(r chi.Router) {
		authHandler.RegisterRoutes(r)
		usersHandler.RegisterRoutes(r)
		locationsHandler.RegisterRoutes(r)
		assignmentsHandler.RegisterRoutes(r)
		addressesHandler.RegisterRoutes(r)
		statusesHandler.RegisterRoutes(r)
		for _, m := range more {
			m.RegisterRoutes(r)
		}
	})
	router.NotFound(func(w http.ResponseWriter, _ *http.Request) {
		status, code := apperrors.HTTP(apperrors.ErrNotFound)
		response.Error(w, status, code, "Route not found")
	})
	return router
}

func serverRequestID(next http.Handler) http.Handler {
	withID := middleware.RequestID(next)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Header.Del(middleware.RequestIDHeader)
		withID.ServeHTTP(w, r)
	})
}

func requestDeadline(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func requestLogger(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now().UTC()
			writer := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
			requestID := middleware.GetReqID(r.Context())
			writer.Header().Set(middleware.RequestIDHeader, requestID)

			next.ServeHTTP(writer, r)
			method := r.Method
			switch method {
			case http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete, http.MethodOptions:
			default:
				method = "OTHER"
			}
			logger.InfoContext(r.Context(), "HTTP request",
				"request_id", requestID,
				"method", method,
				"route", chi.RouteContext(r.Context()).RoutePattern(),
				"status", writer.Status(),
				"duration_ms", float64(time.Since(start))/float64(time.Millisecond),
			)
		})
	}
}

func recoverer(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				if err := recover(); err != nil {
					if err == http.ErrAbortHandler {
						panic(err)
					}
					logger.ErrorContext(r.Context(), "HTTP handler panicked",
						"request_id", middleware.GetReqID(r.Context()))
					if writer, ok := w.(middleware.WrapResponseWriter); ok && writer.Status() != 0 {
						panic(http.ErrAbortHandler)
					}
					response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Internal server error")
				}
			}()
			next.ServeHTTP(w, r)
		})
	}
}
