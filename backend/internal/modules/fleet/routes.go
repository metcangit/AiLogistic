package fleet

import (
	"github.com/go-chi/chi/v5"

	"logistics/internal/middleware"
	"logistics/internal/rbac"
)

func (h *Handler) RegisterRoutes(r chi.Router) {
	protected := r.With(h.authenticate)
	// Vehicle types feed the new-request form and the vendor's vehicle picker.
	protected.Get("/vehicle-types", h.listVehicleTypes)

	vendor := protected.With(middleware.RequirePermission(rbac.BidsRespond))
	vendor.Get("/carriers/me", h.myCarrier)
	vendor.Get("/carriers/me/vehicles", h.myVehicles)
	vendor.Get("/carriers/me/drivers", h.myDrivers)

	read := protected.With(middleware.RequirePermission(rbac.FleetRead))
	read.Get("/carriers", h.listCarriers)
	read.Get("/carriers/{code}", h.getCarrier)

	manage := protected.With(middleware.RequirePermission(rbac.FleetManage))
	manage.Post("/vehicle-types", h.createVehicleType)
	manage.Post("/carriers", h.createCarrier)
	manage.Post("/carriers/{code}/vehicles", h.createVehicle)
	manage.Post("/carriers/{code}/drivers", h.createDriver)
	manage.Put("/carriers/{code}/users/{userCode}", h.linkUser)
	manage.Delete("/carriers/{code}/users/{userCode}", h.unlinkUser)
}
