package locations

import (
	"github.com/go-chi/chi/v5"

	"logistics/internal/middleware"
	"logistics/internal/rbac"
)

func (h *Handler) RegisterRoutes(r chi.Router) {
	protected := r.With(h.authenticate)
	read := protected.With(middleware.RequirePermission(rbac.LocationsRead))
	read.Get("/cities", h.listCities)
	read.Get("/cities/{code}", h.getCity)
	read.Get("/branches", h.listBranches)
	read.Get("/branches/{code}", h.getBranch)

	create := protected.With(middleware.RequirePermission(rbac.LocationsCreate))
	create.Post("/cities", h.createCity)
	create.Post("/branches", h.createBranch)

	update := protected.With(middleware.RequirePermission(rbac.LocationsUpdate))
	update.Patch("/cities/{code}", h.updateCity)
	update.Patch("/branches/{code}", h.updateBranch)
}
