package vehiclecapacities

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	chimiddleware "github.com/go-chi/chi/v5/middleware"

	"logistics/internal/middleware"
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

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	includePast := false
	if v := q.Get("includePast"); v != "" {
		var err error
		if includePast, err = strconv.ParseBool(v); err != nil {
			h.respond(w, r, 0, nil, invalid("includePast must be true or false"))
			return
		}
	}
	out, err := h.service.List(r.Context(), caller(r), Filter{CarrierCode: q.Get("carrierCode"),
		VehicleTypeCode: q.Get("vehicleTypeCode"), From: q.Get("from"), To: q.Get("to"), IncludePast: includePast})
	h.respond(w, r, http.StatusOK, out, err)
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	out, err := h.service.Get(r.Context(), caller(r), chi.URLParam(r, "code"))
	h.respond(w, r, http.StatusOK, out, err)
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	in, err := decode(w, r)
	if err != nil {
		h.respond(w, r, 0, nil, err)
		return
	}
	out, err := h.service.Create(r.Context(), caller(r), in)
	h.respond(w, r, http.StatusCreated, out, err)
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	in, err := decode(w, r)
	if err != nil {
		h.respond(w, r, 0, nil, err)
		return
	}
	out, err := h.service.Update(r.Context(), caller(r), chi.URLParam(r, "code"), in)
	h.respond(w, r, http.StatusOK, out, err)
}

func (h *Handler) delete(w http.ResponseWriter, r *http.Request) {
	out, err := h.service.Delete(r.Context(), caller(r), chi.URLParam(r, "code"))
	h.respond(w, r, http.StatusOK, out, err)
}

func caller(r *http.Request) Caller {
	user, _ := middleware.AuthUserFromContext(r.Context())
	return Caller{UserCode: user.Code, Role: user.Role}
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
		h.logger.ErrorContext(r.Context(), "vehicle capacity request failed", "request_id", chimiddleware.GetReqID(r.Context()), "error", err)
	}
	response.Error(w, status, code, message)
}

func decode(w http.ResponseWriter, r *http.Request) (Input, error) {
	var input *Input
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil || input == nil || decoder.Decode(new(any)) != io.EOF {
		return Input{}, invalid("body must contain one JSON object with supported fields")
	}
	return *input, nil
}
