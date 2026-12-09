package auth

import (
	"github.com/go-chi/chi/v5"

	"logistics/internal/middleware"
)

func (h *Handler) RegisterRoutes(r chi.Router) {
	r.Post("/auth/login", h.login)
	r.Post("/auth/refresh", h.refresh)
	r.Post("/auth/logout", h.logout)
	protected := r.With(middleware.Auth(h.service.ParseAccessToken))
	protected.Get("/auth/me", h.me)
	protected.Post("/auth/logout-all", h.logoutAll)
}
