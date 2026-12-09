package bookings

import (
	"errors"
	"net/http"

	apperrors "logistics/internal/shared/errors"
)

// Error is a refusal the frontend branches on by Code, as listed in the contract's error table.
type Error struct {
	Status  int
	Code    string
	Message string
	Details map[string]any
}

func (e *Error) Error() string { return e.Message }

// Unwrap lets the shared HTTP mapping and errors.Is still see the general kind.
func (e *Error) Unwrap() error {
	switch e.Status {
	case http.StatusNotFound:
		return apperrors.ErrNotFound
	case http.StatusForbidden:
		return apperrors.ErrForbidden
	case http.StatusConflict:
		return apperrors.ErrConflict
	case http.StatusBadRequest, http.StatusUnprocessableEntity:
		return apperrors.ErrValidation
	}
	return nil
}

func validation(message string, fields map[string]any) error {
	return &Error{Status: http.StatusBadRequest, Code: "VALIDATION_ERROR", Message: message, Details: fields}
}

func refused(status int, code, message string) error {
	return &Error{Status: status, Code: code, Message: message}
}

func invalidTransition(message, current string) error {
	return &Error{Status: http.StatusConflict, Code: "INVALID_TRANSITION", Message: message, Details: map[string]any{"current": current}}
}

var (
	errForbidden = &Error{Status: http.StatusForbidden, Code: "FORBIDDEN", Message: "Forbidden"}
	errNotFound  = &Error{Status: http.StatusNotFound, Code: "NOT_FOUND", Message: "Not found"}
)

func asBookingError(err error) (*Error, bool) {
	var e *Error
	ok := errors.As(err, &e)
	return e, ok
}
