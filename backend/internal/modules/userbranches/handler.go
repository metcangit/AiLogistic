package userbranches

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	chimiddleware "github.com/go-chi/chi/v5/middleware"

	"logistics/internal/middleware"
	"logistics/internal/rbac"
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

func (h *Handler) assignCity(w http.ResponseWriter, r *http.Request) {
	input, err := decodeInput[AssignCityInput](w, r)
	if err == nil {
		err = h.service.AssignCity(r.Context(), chi.URLParam(r, "code"), input.CityCode)
	}
	h.respond(w, r, http.StatusNoContent, nil, err)
}

func (h *Handler) listBranches(w http.ResponseWriter, r *http.Request) {
	code := chi.URLParam(r, "code")
	user, ok := middleware.AuthUserFromContext(r.Context())
	if !ok || (user.Code != code && !rbac.Can(user.Role, rbac.UsersRead)) {
		h.respond(w, r, 0, nil, apperrors.ErrForbidden)
		return
	}
	result, err := h.service.ListBranches(r.Context(), code)
	h.respond(w, r, http.StatusOK, result, err)
}

func (h *Handler) assignBranch(w http.ResponseWriter, r *http.Request) {
	input, err := decodeInput[AssignBranchInput](w, r)
	if err != nil {
		h.respond(w, r, 0, nil, err)
		return
	}
	result, err := h.service.AssignBranch(r.Context(), chi.URLParam(r, "code"), input)
	h.respond(w, r, http.StatusCreated, result, err)
}

func (h *Handler) switchDefault(w http.ResponseWriter, r *http.Request) {
	input, err := decodeInput[SwitchDefaultInput](w, r)
	if err == nil {
		err = h.service.SwitchDefault(r.Context(), chi.URLParam(r, "code"), input.BranchCode)
	}
	h.respond(w, r, http.StatusNoContent, nil, err)
}

func (h *Handler) removeBranch(w http.ResponseWriter, r *http.Request) {
	err := h.service.RemoveBranch(r.Context(), chi.URLParam(r, "code"), chi.URLParam(r, "branchCode"))
	h.respond(w, r, http.StatusNoContent, nil, err)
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
	var validation validationError
	switch {
	case errors.As(err, &validation):
		message = validation.Error()
	case status == http.StatusConflict:
		message = "Branch is already assigned"
	case status == http.StatusInternalServerError:
		h.logger.ErrorContext(r.Context(), "user assignments request failed", "request_id", chimiddleware.GetReqID(r.Context()))
	}
	response.Error(w, status, code, message)
}

func decodeInput[T any](w http.ResponseWriter, r *http.Request) (T, error) {
	var input *T
	var zero T
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil || input == nil || decoder.Decode(new(any)) != io.EOF {
		return zero, invalid("body must contain one JSON object with supported assignment fields")
	}
	return *input, nil
}
