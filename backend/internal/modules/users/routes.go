package users

import (
	"github.com/go-chi/chi/v5"

	"logistics/internal/middleware"
	"logistics/internal/rbac"
)

// RegisterRoutes adds the users endpoints to a router supplied by the caller.
func (h *Handler) RegisterRoutes(r chi.Router) {
	protected := r.With(h.authenticate)
	protected.With(middleware.RequirePermission(rbac.UsersCreate)).Post("/users", h.create)
	read := protected.With(middleware.RequirePermission(rbac.UsersRead))
	read.Get("/users", h.list)
	read.Get("/users/{code}", h.get)
	protected.With(middleware.RequirePermission(rbac.UsersUpdate)).Patch("/users/{code}", h.update)
}
