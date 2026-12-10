package bookings

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgconn"

	"logistics/internal/shared/basemodel"
	"logistics/internal/shared/codes"
)

type BookingConfigField struct {
	basemodel.Model
	Name       *string `json:"name"`
	SettingKey *string `json:"settingKey"`
}

func (s *Service) ListBookingConfigFields(ctx context.Context) ([]BookingConfigField, error) {
	return s.repo.listBookingConfigFields(ctx)
}

func (s *Service) SaveBookingConfigField(ctx context.Context, code, name string) (BookingConfigField, error) {
	if code != "" && !codes.Validate(codes.BCF, code) {
		return BookingConfigField{}, errNotFound
	}
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > 100 || strings.ContainsRune(name, 0) {
		return BookingConfigField{}, validation("Some fields need attention.", map[string]any{"name": "must be between 1 and 100 characters"})
	}
	var field BookingConfigField
	var err error
	if code == "" {
		field, err = s.repo.createBookingConfigField(ctx, name, basemodel.Actor(ctx))
	} else {
		field, err = s.repo.updateBookingConfigField(ctx, code, name, basemodel.Actor(ctx))
	}
	if isNoRows(err) {
		return BookingConfigField{}, errNotFound
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.ConstraintName == "booking_config_fields_name_key" {
		return BookingConfigField{}, &Error{Status: http.StatusConflict, Code: "CONFLICT",
			Message: "A setting already has that name.", Details: map[string]any{"name": "is already in use"}}
	}
	return field, err
}

func (s *Service) DeleteBookingConfigField(ctx context.Context, code string) error {
	if !codes.Validate(codes.BCF, code) {
		return errNotFound
	}
	return s.repo.inTx(ctx, func(ctx context.Context) error {
		if err := s.repo.lockCustomBookingConfigField(ctx, code); isNoRows(err) {
			return errNotFound
		} else if err != nil {
			return err
		}
		used, err := s.repo.bookingConfigFieldInUse(ctx, code)
		if err != nil {
			return err
		}
		if used {
			return &Error{Status: http.StatusConflict, Code: "CONFLICT",
				Message: "Remove this setting from every booking config and save those configs before deleting it."}
		}
		return s.repo.deleteBookingConfigField(ctx, code)
	})
}
