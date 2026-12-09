package statuses

import (
	"github.com/go-chi/chi/v5"

	"logistics/internal/middleware"
	"logistics/internal/rbac"
)

func (h *Handler) RegisterRoutes(r chi.Router) {
	protected := r.With(h.authenticate)
	read := protected.With(middleware.RequirePermission(rbac.StatusesRead))
	read.Get("/statuses", h.list)
	read.Get("/statuses/{code}", h.get)
	protected.With(middleware.RequirePermission(rbac.StatusesCreate)).Post("/statuses", h.create)
	protected.With(middleware.RequirePermission(rbac.StatusesUpdate)).Patch("/statuses/{code}", h.update)
}
