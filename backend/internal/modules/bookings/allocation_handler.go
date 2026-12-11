package bookings

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

func (h *Handler) listAllocationRules(w http.ResponseWriter, r *http.Request) {
	out, err := h.service.ListAllocationRules(r.Context())
	h.respond(w, r, http.StatusOK, out, err)
}

func (h *Handler) getAllocationRule(w http.ResponseWriter, r *http.Request) {
	out, err := h.service.GetAllocationRule(r.Context(), chi.URLParam(r, "code"))
	h.respond(w, r, http.StatusOK, out, err)
}

func (h *Handler) saveAllocationRule(w http.ResponseWriter, r *http.Request) {
	input, err := decode[AllocationRuleInput](w, r)
	if err != nil {
		h.respond(w, r, 0, nil, err)
		return
	}
	code := chi.URLParam(r, "code")
	status := http.StatusOK
	if code == "" {
		status = http.StatusCreated
	}
	out, err := h.service.SaveAllocationRule(r.Context(), code, input)
	h.respond(w, r, status, out, err)
}

func (h *Handler) deactivateAllocationRule(w http.ResponseWriter, r *http.Request) {
	out, err := h.service.DeactivateAllocationRule(r.Context(), chi.URLParam(r, "code"))
	h.respond(w, r, http.StatusOK, out, err)
}

func (h *Handler) listAllocations(w http.ResponseWriter, r *http.Request) {
	out, err := h.service.ListAllocations(r.Context(), chi.URLParam(r, "code"))
	h.respond(w, r, http.StatusOK, out, err)
}
