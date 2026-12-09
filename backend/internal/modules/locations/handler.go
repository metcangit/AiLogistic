package locations

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	apperrors "logistics/internal/shared/errors"
	"logistics/internal/shared/response"
)

type Handler struct {
	service      *Service
	logger       *slog.Logger
	authenticate func(http.Handler) http.Handler
}

func NewHandler(service *Service, logger *slog.Logger, authenticate func(http.Handler) http.Handler) *Handler {
	return &Handler{service: service, logger: logger, authenticate: authenticate}
}

func (h *Handler) createCity(w http.ResponseWriter, r *http.Request) {
	input, err := decodeInput[CityInput](w, r)
	if err != nil {
		h.respond(w, r, 0, nil, err)
		return
	}
	city, err := h.service.CreateCity(r.Context(), input)
	h.respond(w, r, http.StatusCreated, city, err)
}

func (h *Handler) listCities(w http.ResponseWriter, r *http.Request) {
	cities, err := h.service.ListCities(r.Context())
	h.respond(w, r, http.StatusOK, cities, err)
}

func (h *Handler) getCity(w http.ResponseWriter, r *http.Request) {
	city, err := h.service.GetCity(r.Context(), chi.URLParam(r, "code"))
	h.respond(w, r, http.StatusOK, city, err)
}

func (h *Handler) updateCity(w http.ResponseWriter, r *http.Request) {
	input, err := decodeInput[CityInput](w, r)
	if err != nil {
		h.respond(w, r, 0, nil, err)
		return
	}
	city, err := h.service.UpdateCity(r.Context(), chi.URLParam(r, "code"), input)
	h.respond(w, r, http.StatusOK, city, err)
}

func (h *Handler) createBranch(w http.ResponseWriter, r *http.Request) {
	input, err := decodeInput[BranchInput](w, r)
	if err != nil {
		h.respond(w, r, 0, nil, err)
		return
	}
	branch, err := h.service.CreateBranch(r.Context(), input)
	h.respond(w, r, http.StatusCreated, branch, err)
}

func (h *Handler) listBranches(w http.ResponseWriter, r *http.Request) {
	branches, err := h.service.ListBranches(r.Context())
	h.respond(w, r, http.StatusOK, branches, err)
}

func (h *Handler) getBranch(w http.ResponseWriter, r *http.Request) {
	branch, err := h.service.GetBranch(r.Context(), chi.URLParam(r, "code"))
	h.respond(w, r, http.StatusOK, branch, err)
}

func (h *Handler) updateBranch(w http.ResponseWriter, r *http.Request) {
	input, err := decodeInput[BranchInput](w, r)
	if err != nil {
		h.respond(w, r, 0, nil, err)
		return
	}
	branch, err := h.service.UpdateBranch(r.Context(), chi.URLParam(r, "code"), input)
	h.respond(w, r, http.StatusOK, branch, err)
}

func (h *Handler) respond(w http.ResponseWriter, r *http.Request, success int, data any, err error) {
	if err == nil {
		response.JSON(w, success, data)
		return
	}
	status, code := apperrors.HTTP(err)
	message := http.StatusText(status)
	var public *publicError
	if errors.As(err, &public) {
		message = public.Error()
	} else if status == http.StatusInternalServerError {
		h.logger.ErrorContext(r.Context(), "locations request failed", "request_id", middleware.GetReqID(r.Context()))
	}
	response.Error(w, status, code, message)
}

func decodeInput[T any](w http.ResponseWriter, r *http.Request) (T, error) {
	var input *T
	var zero T
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil || input == nil || decoder.Decode(new(any)) != io.EOF {
		return zero, invalid("body must contain one JSON object with supported location fields")
	}
	return *input, nil
}
