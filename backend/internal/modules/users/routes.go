package users

import "github.com/go-chi/chi/v5"

// RegisterRoutes adds the users endpoints to a router supplied by the caller.
func (h *Handler) RegisterRoutes(r chi.Router) {
	r.Post("/users", h.create)
	r.Get("/users", h.list)
	r.Get("/users/{code}", h.get)
	r.Patch("/users/{code}", h.update)
}
