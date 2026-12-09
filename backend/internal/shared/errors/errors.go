package errors

import (
	"errors"
	"net/http"
)

type kind string

func (k kind) Error() string { return string(k) }

const (
	ErrNotFound     kind = "not found"
	ErrConflict     kind = "conflict"
	ErrUnauthorized kind = "unauthorized"
	ErrForbidden    kind = "forbidden"
	ErrValidation   kind = "validation failed"
)

// HTTP maps an error or wrapped error to a status and public error code.
func HTTP(err error) (status int, code string) {
	switch {
	case errors.Is(err, ErrNotFound):
		return http.StatusNotFound, "NOT_FOUND"
	case errors.Is(err, ErrConflict):
		return http.StatusConflict, "CONFLICT"
	case errors.Is(err, ErrUnauthorized):
		return http.StatusUnauthorized, "UNAUTHORIZED"
	case errors.Is(err, ErrForbidden):
		return http.StatusForbidden, "FORBIDDEN"
	case errors.Is(err, ErrValidation):
		return http.StatusBadRequest, "VALIDATION_ERROR"
	default:
		return http.StatusInternalServerError, "INTERNAL_ERROR"
	}
}
