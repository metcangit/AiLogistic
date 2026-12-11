package bidpriorities

import (
	"github.com/go-chi/chi/v5"

	"logistics/internal/middleware"
	"logistics/internal/rbac"
)

func (h *Handler) RegisterRoutes(r chi.Router) {
	protected := r.With(h.authenticate)
	read := protected.With(middleware.RequirePermission(rbac.BidPrioritiesRead))
	read.Get("/bid-priorities", h.listPriorities)
	read.Get("/bid-allocation-criteria", h.listCriteria)
	read.Get("/bid-broadcast-settings", h.getBroadcastSettings)

	manage := protected.With(middleware.RequirePermission(rbac.BidPrioritiesManage))
	manage.Post("/bid-priorities", h.createPriority)
	manage.Put("/bid-priorities/{code}", h.updatePriority)
	manage.Put("/bid-broadcast-settings", h.updateBroadcastSettings)
	manage.Post("/bid-allocation-criteria", h.addCriteria)
	manage.Put("/bid-allocation-criteria/{code}", h.updateCriteria)
	manage.Delete("/bid-allocation-criteria/{code}", h.removeCriteria)
}
