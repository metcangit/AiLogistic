package userbranches

import (
	"github.com/go-chi/chi/v5"

	"logistics/internal/middleware"
	"logistics/internal/rbac"
)

func (h *Handler) RegisterRoutes(r chi.Router) {
	protected := r.With(h.authenticate)
	protected.With(middleware.RequirePermission(rbac.UserBranchesReadOwn)).
		Get("/users/{code}/branches", h.listBranches)

	update := protected.With(middleware.RequirePermission(rbac.UsersUpdate))
	update.Put("/users/{code}/city", h.assignCity)
	branches := update.With(middleware.RequirePermission(rbac.UserBranchesUpdate))
	branches.Post("/users/{code}/branches", h.assignBranch)
	branches.Put("/users/{code}/branches/default", h.switchDefault)
	branches.Delete("/users/{code}/branches/{branchCode}", h.removeBranch)
}
