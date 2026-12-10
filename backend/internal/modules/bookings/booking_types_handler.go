package bookings

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"logistics/internal/middleware"
	"logistics/internal/rbac"
)

func (h *Handler) listBookingTypes(w http.ResponseWriter, r *http.Request) {
	user, _ := middleware.AuthUserFromContext(r.Context())
	activeOnly := !rbac.Can(user.Role, rbac.BookingTypesManage) || r.URL.Query().Get("active") == "true"
	out, err := h.service.ListBookingTypes(r.Context(), activeOnly)
	h.respond(w, r, http.StatusOK, out, err)
}

func (h *Handler) saveBookingType(w http.ResponseWriter, r *http.Request) {
	input, err := decode[BookingTypeInput](w, r)
	if err != nil {
		h.respond(w, r, 0, nil, err)
		return
	}
	code := chi.URLParam(r, "code")
	status := http.StatusOK
	if code == "" {
		status = http.StatusCreated
	}
	out, err := h.service.SaveBookingType(r.Context(), code, input)
	h.respond(w, r, status, out, err)
}

func (h *Handler) listBookingConfigFields(w http.ResponseWriter, r *http.Request) {
	out, err := h.service.ListBookingConfigFields(r.Context())
	h.respond(w, r, http.StatusOK, out, err)
}

func (h *Handler) saveBookingConfigField(w http.ResponseWriter, r *http.Request) {
	input, err := decode[struct {
		Name string `json:"name"`
	}](w, r)
	if err != nil {
		h.respond(w, r, 0, nil, err)
		return
	}
	code := chi.URLParam(r, "code")
	status := http.StatusOK
	if code == "" {
		status = http.StatusCreated
	}
	out, err := h.service.SaveBookingConfigField(r.Context(), code, input.Name)
	h.respond(w, r, status, out, err)
}

func (h *Handler) deleteBookingConfigField(w http.ResponseWriter, r *http.Request) {
	if err := h.service.DeleteBookingConfigField(r.Context(), chi.URLParam(r, "code")); err != nil {
		h.respond(w, r, 0, nil, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
