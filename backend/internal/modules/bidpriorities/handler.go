package bidpriorities

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	chimiddleware "github.com/go-chi/chi/v5/middleware"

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

func (h *Handler) listPriorities(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	out, err := h.service.ListPriorities(r.Context(), PriorityFilter{
		OriginBranchCode: q.Get("originBranchCode"), DestinationBranchCode: q.Get("destinationBranchCode"),
		VehicleTypeCode: q.Get("vehicleTypeCode"), CarrierCode: q.Get("carrierCode")})
	h.respond(w, r, http.StatusOK, out, err)
}

func (h *Handler) createPriority(w http.ResponseWriter, r *http.Request) {
	in, err := decode[PriorityInput](w, r)
	if err != nil {
		h.respond(w, r, 0, nil, err)
		return
	}
	out, err := h.service.CreatePriority(r.Context(), in)
	h.respond(w, r, http.StatusCreated, out, err)
}

func (h *Handler) updatePriority(w http.ResponseWriter, r *http.Request) {
	in, err := decode[PriorityUpdate](w, r)
	if err != nil {
		h.respond(w, r, 0, nil, err)
		return
	}
	out, err := h.service.UpdatePriority(r.Context(), chi.URLParam(r, "code"), in)
	h.respond(w, r, http.StatusOK, out, err)
}

func (h *Handler) getBroadcastSettings(w http.ResponseWriter, r *http.Request) {
	out, err := h.service.BroadcastSettings(r.Context())
	h.respond(w, r, http.StatusOK, out, err)
}

func (h *Handler) updateBroadcastSettings(w http.ResponseWriter, r *http.Request) {
	in, err := decode[BroadcastSettings](w, r)
	if err != nil {
		h.respond(w, r, 0, nil, err)
		return
	}
	out, err := h.service.UpdateBroadcastSettings(r.Context(), in)
	h.respond(w, r, http.StatusOK, out, err)
}

func (h *Handler) listCriteria(w http.ResponseWriter, r *http.Request) {
	out, err := h.service.ListCriteria(r.Context())
	h.respond(w, r, http.StatusOK, out, err)
}

func (h *Handler) updateCriteria(w http.ResponseWriter, r *http.Request) {
	in, err := decode[CriteriaUpdate](w, r)
	if err != nil {
		h.respond(w, r, 0, nil, err)
		return
	}
	out, err := h.service.UpdateCriteria(r.Context(), chi.URLParam(r, "code"), in)
	h.respond(w, r, http.StatusOK, out, err)
}

func (h *Handler) addCriteria(w http.ResponseWriter, r *http.Request) {
	in, err := decode[struct {
		CriteriaType string `json:"criteriaType"`
	}](w, r)
	if err != nil {
		h.respond(w, r, 0, nil, err)
		return
	}
	out, err := h.service.AddCriteria(r.Context(), in.CriteriaType)
	h.respond(w, r, http.StatusCreated, out, err)
}

func (h *Handler) removeCriteria(w http.ResponseWriter, r *http.Request) {
	if err := h.service.RemoveCriteria(r.Context(), chi.URLParam(r, "code")); err != nil {
		h.respond(w, r, 0, nil, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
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
		h.logger.ErrorContext(r.Context(), "bid priority request failed", "request_id", chimiddleware.GetReqID(r.Context()), "error", err)
	}
	response.Error(w, status, code, message)
}

func decode[T any](w http.ResponseWriter, r *http.Request) (T, error) {
	var input *T
	var zero T
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil || input == nil || decoder.Decode(new(any)) != io.EOF {
		return zero, invalid("body must contain one JSON object with supported fields")
	}
	return *input, nil
}
