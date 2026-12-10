package fleet

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"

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

func (h *Handler) listVehicleTypes(w http.ResponseWriter, r *http.Request) {
	list, err := h.service.ListVehicleTypes(r.Context())
	h.respond(w, r, http.StatusOK, list, err)
}

func (h *Handler) createVehicleType(w http.ResponseWriter, r *http.Request) {
	in, err := decode[VehicleTypeInput](w, r)
	if err != nil {
		h.respond(w, r, 0, nil, err)
		return
	}
	out, err := h.service.CreateVehicleType(r.Context(), in)
	h.respond(w, r, http.StatusCreated, out, err)
}

func (h *Handler) updateVehicleType(w http.ResponseWriter, r *http.Request) {
	in, err := decode[VehicleTypePatch](w, r)
	if err != nil {
		h.respond(w, r, 0, nil, err)
		return
	}
	out, err := h.service.UpdateVehicleType(r.Context(), chi.URLParam(r, "code"), in)
	h.respond(w, r, http.StatusOK, out, err)
}

func (h *Handler) listAllVehicles(w http.ResponseWriter, r *http.Request) {
	list, err := h.service.ListAllVehicles(r.Context())
	h.respond(w, r, http.StatusOK, list, err)
}

func (h *Handler) listCarriers(w http.ResponseWriter, r *http.Request) {
	list, err := h.service.ListCarriers(r.Context())
	h.respond(w, r, http.StatusOK, list, err)
}

func (h *Handler) getCarrier(w http.ResponseWriter, r *http.Request) {
	out, err := h.service.GetCarrier(r.Context(), chi.URLParam(r, "code"))
	h.respond(w, r, http.StatusOK, out, err)
}

func (h *Handler) createCarrier(w http.ResponseWriter, r *http.Request) {
	in, err := decode[CarrierInput](w, r)
	if err != nil {
		h.respond(w, r, 0, nil, err)
		return
	}
	out, err := h.service.CreateCarrier(r.Context(), in)
	h.respond(w, r, http.StatusCreated, out, err)
}

func (h *Handler) createVehicle(w http.ResponseWriter, r *http.Request) {
	in, err := decode[VehicleInput](w, r)
	if err != nil {
		h.respond(w, r, 0, nil, err)
		return
	}
	out, err := h.service.CreateVehicle(r.Context(), chi.URLParam(r, "code"), in)
	h.respond(w, r, http.StatusCreated, out, err)
}

func (h *Handler) updateCarrier(w http.ResponseWriter, r *http.Request) {
	in, err := decode[CarrierPatch](w, r)
	if err != nil {
		h.respond(w, r, 0, nil, err)
		return
	}
	out, err := h.service.UpdateCarrier(r.Context(), chi.URLParam(r, "code"), in)
	h.respond(w, r, http.StatusOK, out, err)
}

func (h *Handler) updateVehicle(w http.ResponseWriter, r *http.Request) {
	in, err := decode[VehiclePatch](w, r)
	if err != nil {
		h.respond(w, r, 0, nil, err)
		return
	}
	out, err := h.service.UpdateVehicle(r.Context(), chi.URLParam(r, "code"), in)
	h.respond(w, r, http.StatusOK, out, err)
}

func (h *Handler) linkUser(w http.ResponseWriter, r *http.Request) {
	err := h.service.LinkUser(r.Context(), chi.URLParam(r, "code"), chi.URLParam(r, "userCode"))
	h.respond(w, r, http.StatusNoContent, nil, err)
}

func (h *Handler) myCarrier(w http.ResponseWriter, r *http.Request) {
	user, _ := middleware.AuthUserFromContext(r.Context())
	out, err := h.service.MyCarrier(r.Context(), user.Code)
	h.respond(w, r, http.StatusOK, out, err)
}

func (h *Handler) myVehicles(w http.ResponseWriter, r *http.Request) {
	user, _ := middleware.AuthUserFromContext(r.Context())
	out, err := h.service.MyVehicles(r.Context(), user.Code, r.URL.Query().Get("vehicleTypeCode"))
	h.respond(w, r, http.StatusOK, out, err)
}

func (h *Handler) myFieldExecutives(w http.ResponseWriter, r *http.Request) {
	user, _ := middleware.AuthUserFromContext(r.Context())
	out, err := h.service.MyFieldExecutives(r.Context(), user.Code)
	h.respond(w, r, http.StatusOK, out, err)
}

func (h *Handler) respond(w http.ResponseWriter, r *http.Request, success int, data any, err error) {
	if err == nil {
		if success == http.StatusNoContent {
			w.WriteHeader(success)
			return
		}
		response.JSON(w, success, data)
		return
	}
	status, code := apperrors.HTTP(err)
	message := http.StatusText(status)
	var public *publicError
	if errors.As(err, &public) {
		message = public.Error()
	} else if status == http.StatusInternalServerError {
		h.logger.ErrorContext(r.Context(), "fleet request failed", "request_id", chimiddleware.GetReqID(r.Context()), "error", err)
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
