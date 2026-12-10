package vehiclecapacities

import (
	"github.com/go-chi/chi/v5"

	"logistics/internal/middleware"
	"logistics/internal/rbac"
)

func (h *Handler) RegisterRoutes(r chi.Router) {
	protected := r.With(h.authenticate)
	read := protected.With(middleware.RequirePermission(rbac.CapacitiesRead))
	read.Get("/vehicle-capacities", h.list)
	read.Get("/vehicle-capacities/{code}", h.get)

	protected.With(middleware.RequirePermission(rbac.CapacitiesCreate)).Post("/vehicle-capacities", h.create)
	protected.With(middleware.RequirePermission(rbac.CapacitiesUpdate)).Put("/vehicle-capacities/{code}", h.update)
	protected.With(middleware.RequirePermission(rbac.CapacitiesDelete)).Delete("/vehicle-capacities/{code}", h.delete)
}
