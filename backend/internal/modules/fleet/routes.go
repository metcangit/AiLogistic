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

	vendor := protected.With(middleware.RequirePermission(rbac.VehiclesReadOwnCarrier))
	vendor.Get("/carriers/me", h.myCarrier)
	vendor.Get("/carriers/me/vehicles", h.myVehicles)
	vendor.Get("/carriers/me/field-executives", h.myFieldExecutives)
	// Deprecated alias of /carriers/me/field-executives; the frontend still calls it.
	vendor.Get("/carriers/me/drivers", h.myFieldExecutives)

	read := protected.With(middleware.RequirePermission(rbac.CarriersRead))
	read.Get("/carriers", h.listCarriers)
	read.Get("/carriers/{code}", h.getCarrier)
	read.Get("/vehicles", h.listAllVehicles)

	protected.With(middleware.RequirePermission(rbac.VehicleTypesCreate)).Post("/vehicle-types", h.createVehicleType)
	protected.With(middleware.RequirePermission(rbac.VehicleTypesUpdate)).Patch("/vehicle-types/{code}", h.updateVehicleType)
	protected.With(middleware.RequirePermission(rbac.CarriersCreate)).Post("/carriers", h.createCarrier)
	protected.With(middleware.RequirePermission(rbac.VehiclesCreate)).Post("/carriers/{code}/vehicles", h.createVehicle)
	protected.With(middleware.RequirePermission(rbac.VehiclesUpdate)).Patch("/vehicles/{code}", h.updateVehicle)
	manage := protected.With(middleware.RequirePermission(rbac.CarriersUpdate))
	manage.Patch("/carriers/{code}", h.updateCarrier)
	// Linking sets users.carrier_code for a vendor or a field executive; they move by being linked to another carrier.
	manage.Put("/carriers/{code}/users/{userCode}", h.linkUser)
}
