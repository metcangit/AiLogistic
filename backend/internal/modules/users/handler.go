package users

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	apperrors "logistics/internal/shared/errors"
	"logistics/internal/shared/response"
)

type Handler struct {
	service *Service
	logger  *slog.Logger
}

func NewHandler(service *Service, logger *slog.Logger) *Handler {
	return &Handler{service: service, logger: logger}
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	var input CreateUserInput
	if err := decodeUserInput(w, r, &input); err != nil {
		h.writeError(w, r, err)
		return
	}
	user, err := h.service.Create(r.Context(), input)
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	response.JSON(w, http.StatusCreated, user)
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	limit, err := queryInt(r, "limit", defaultLimit)
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	offset, err := queryInt(r, "offset", 0)
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	page, err := h.service.List(r.Context(), limit, offset)
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	response.JSON(w, http.StatusOK, page)
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	user, err := h.service.GetByCode(r.Context(), chi.URLParam(r, "code"))
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	response.JSON(w, http.StatusOK, user)
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	code := chi.URLParam(r, "code")
	if err := validateCode(code); err != nil {
		h.writeError(w, r, err)
		return
	}
	var input UpdateUserInput
	if err := decodeUserInput(w, r, &input); err != nil {
		h.writeError(w, r, err)
		return
	}
	user, err := h.service.Update(r.Context(), code, input)
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	response.JSON(w, http.StatusOK, user)
}

func (h *Handler) writeError(w http.ResponseWriter, r *http.Request, err error) {
	status, code := apperrors.HTTP(err)
	message := http.StatusText(status)
	var field *fieldError
	if errors.As(err, &field) {
		message = field.Error()
	} else if status == http.StatusNotFound {
		message = "User not found"
	} else if status == http.StatusInternalServerError {
		h.logger.ErrorContext(r.Context(), "users request failed", "request_id", middleware.GetReqID(r.Context()))
		message = "Internal server error"
	}
	response.Error(w, status, code, message)
}

func decodeUserInput(w http.ResponseWriter, r *http.Request, input any) error {
	reader := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10))
	reader.DisallowUnknownFields()
	if err := reader.Decode(input); err != nil {
		var typeError *json.UnmarshalTypeError
		if errors.As(err, &typeError) && typeError.Field != "" {
			return invalid(typeError.Field, "must be a JSON "+typeError.Type.Kind().String())
		}
		return invalid("body", "must be a JSON object with supported user fields")
	}
	if err := reader.Decode(new(any)); err != io.EOF {
		return invalid("body", "must contain exactly one JSON object")
	}
	return nil
}

func queryInt(r *http.Request, field string, fallback int) (int, error) {
	values := r.URL.Query()[field]
	if len(values) == 0 {
		return fallback, nil
	}
	if len(values) != 1 {
		return 0, invalid(field, "must be provided once")
	}
	value, err := strconv.Atoi(values[0])
	if err != nil {
		return 0, invalid(field, "must be an integer")
	}
	return value, nil
}
