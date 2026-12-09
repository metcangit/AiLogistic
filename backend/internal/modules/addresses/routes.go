package addresses

import (
	"github.com/go-chi/chi/v5"

	"logistics/internal/middleware"
	"logistics/internal/rbac"
)

func (h *Handler) RegisterRoutes(r chi.Router) {
	protected := r.With(h.authenticate)
	read := protected.With(middleware.RequirePermission(rbac.AddressesRead))
	read.Get("/addresses", h.list)
	read.Get("/addresses/{code}", h.get)
	protected.With(middleware.RequirePermission(rbac.AddressesCreate)).Post("/addresses", h.create)
	protected.With(middleware.RequirePermission(rbac.AddressesUpdate)).Patch("/addresses/{code}", h.update)
}
