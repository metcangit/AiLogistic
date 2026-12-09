package statuses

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

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	input, err := decodeInput(w, r)
	if err != nil {
		h.respond(w, r, 0, nil, err)
		return
	}
	status, err := h.service.Create(r.Context(), input)
	h.respond(w, r, http.StatusCreated, status, err)
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	var statusType *string
	if query.Has("type") {
		value := query.Get("type")
		statusType = &value
	}
	statuses, err := h.service.List(r.Context(), statusType)
	h.respond(w, r, http.StatusOK, statuses, err)
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	status, err := h.service.Get(r.Context(), chi.URLParam(r, "code"))
	h.respond(w, r, http.StatusOK, status, err)
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	input, err := decodeInput(w, r)
	if err != nil {
		h.respond(w, r, 0, nil, err)
		return
	}
	status, err := h.service.Update(r.Context(), chi.URLParam(r, "code"), input)
	h.respond(w, r, http.StatusOK, status, err)
}

func (h *Handler) respond(w http.ResponseWriter, r *http.Request, success int, data any, err error) {
	if err == nil {
		response.JSON(w, success, data)
		return
	}
	status, code := apperrors.HTTP(err)
	message := http.StatusText(status)
	var validation fieldError
	if errors.As(err, &validation) {
		message = validation.Error()
	} else if status == http.StatusInternalServerError {
		h.logger.ErrorContext(r.Context(), "statuses request failed", "request_id", middleware.GetReqID(r.Context()))
	}
	response.Error(w, status, code, message)
}

func decodeInput(w http.ResponseWriter, r *http.Request) (Input, error) {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10))
	decoder.DisallowUnknownFields()
	var input *Input
	if err := decoder.Decode(&input); err != nil || input == nil || decoder.Decode(new(any)) != io.EOF {
		return Input{}, invalid("body must contain one JSON object with supported status fields")
	}
	return *input, nil
}
