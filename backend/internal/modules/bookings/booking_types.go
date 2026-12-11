package bookings

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgconn"

	"logistics/internal/shared/basemodel"
	"logistics/internal/shared/codes"
)

type BookingType struct {
	basemodel.Model
	Name               *string         `json:"name"`
	AllowVendorBidding *bool           `json:"allowVendorBidding"`
	IsActive           *bool           `json:"isActive"`
	CustomSettings     map[string]bool `json:"customSettings,omitempty"`
	RequestDefaults
}

// RequestDefaults are what a booking config sets on each new request. A nil value means the system default.
type RequestDefaults struct {
	ApprovalMode           *string `json:"approvalMode"`
	MaxBidResponses        *int    `json:"maxBidResponses"`
	RequestExpiryMin       *int    `json:"requestExpiryMin"`
	BidExpiryMin           *int    `json:"bidExpiryMin"`
	VehicleDetailsRequired *bool   `json:"vehicleDetailsRequired"`
	VehicleDetailsDueHours *int    `json:"vehicleDetailsDueHours"`
}

type BookingTypeInput struct {
	Name               string           `json:"name"`
	AllowVendorBidding *bool            `json:"allowVendorBidding"`
	IsActive           *bool            `json:"isActive"`
	CustomSettings     map[string]*bool `json:"customSettings"`
	RequestDefaults
}

func outOf(v *int, lo, hi int) bool { return v != nil && (*v < lo || *v > hi) }

func validateBookingType(in BookingTypeInput) (BookingTypeInput, error) {
	in.Name = strings.TrimSpace(in.Name)
	fields := map[string]any{}
	if in.Name == "" || utf8.RuneCountInString(in.Name) > 100 || strings.ContainsRune(in.Name, 0) {
		fields["name"] = "must be between 1 and 100 characters"
	}
	if in.AllowVendorBidding == nil {
		fields["allowVendorBidding"] = "choose whether vendors set their own rates"
	}
	if in.ApprovalMode != nil && *in.ApprovalMode == "" {
		in.ApprovalMode = nil
	}
	if in.ApprovalMode != nil && !slices.Contains(approvalModes, *in.ApprovalMode) {
		fields["approvalMode"] = "must be MANUAL, AUTO_FIRST_ACCEPT or AUTO_LOWEST_RATE"
	}
	if in.AllowVendorBidding != nil && !*in.AllowVendorBidding {
		if in.ApprovalMode != nil && *in.ApprovalMode == ApprovalAutoLowestRate {
			fields["approvalMode"] = "lowest-rate approval needs vendors to set their own rates"
		}
		in.MaxBidResponses = nil // a fixed rate goes to the first vendor who accepts
	}
	if outOf(in.MaxBidResponses, 1, 20) {
		fields["maxBidResponses"] = "must be between 1 and 20"
	}
	if outOf(in.RequestExpiryMin, 1, maxExpiryMin) {
		fields["requestExpiryMin"] = "must be between 1 and 10080"
	}
	if outOf(in.BidExpiryMin, 1, maxExpiryMin) {
		fields["bidExpiryMin"] = "must be between 1 and 10080"
	}
	if outOf(in.VehicleDetailsDueHours, 1, 168) {
		fields["vehicleDetailsDueHours"] = "must be between 1 and 168"
	}
	if len(fields) != 0 {
		return BookingTypeInput{}, validation("Some fields need attention.", fields)
	}
	return in, nil
}

func (s *Service) ListBookingTypes(ctx context.Context, activeOnly bool) ([]BookingType, error) {
	return s.repo.listBookingTypes(ctx, activeOnly)
}

func (s *Service) SaveBookingType(ctx context.Context, code string, input BookingTypeInput) (BookingType, error) {
	in, err := validateBookingType(input)
	if err != nil {
		return BookingType{}, err
	}
	if code != "" && !codes.Validate(codes.BTY, code) {
		return BookingType{}, errNotFound
	}
	var row BookingType
	err = s.repo.inTx(ctx, func(ctx context.Context) error {
		if len(in.CustomSettings) > 0 {
			if err := s.validateCustomBookingSettings(ctx, in.CustomSettings); err != nil {
				return err
			}
		}
		var err error
		row, err = s.repo.saveBookingType(ctx, code, in, basemodel.Actor(ctx))
		return err
	})
	if isNoRows(err) {
		return BookingType{}, errNotFound
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.ConstraintName == "booking_types_name_key" {
		return BookingType{}, &Error{Status: http.StatusConflict, Code: "CONFLICT", Message: "A booking config already has that name.",
			Details: map[string]any{"name": "is already in use"}}
	}
	return row, err
}

func (s *Service) validateCustomBookingSettings(ctx context.Context, settings map[string]*bool) error {
	fieldCodes := make([]string, 0, len(settings))
	for code, value := range settings {
		if !codes.Validate(codes.BCF, code) || value == nil {
			return validation("Choose a saved custom setting and a Yes or No value.", map[string]any{"customSettings": "invalid custom setting"})
		}
		fieldCodes = append(fieldCodes, code)
	}
	encoded, err := json.Marshal(settings)
	if err != nil {
		return err
	}
	// PostgreSQL adds whitespace to the JSON object representation.
	if len(encoded)+2*len(settings) > 64<<10 {
		return validation("Custom settings exceed 64 KB.", map[string]any{"customSettings": "object is too large"})
	}
	count, err := s.repo.lockCustomBookingConfigFields(ctx, fieldCodes)
	if err != nil {
		return err
	}
	if count != len(fieldCodes) {
		return validation("Choose only saved custom settings.", map[string]any{"customSettings": "unknown custom setting"})
	}
	return nil
}

func (s *Service) bookingTypeForRequest(ctx context.Context, code string) (BookingType, error) {
	row, err := s.repo.lockActiveBookingType(ctx, code)
	if isNoRows(err) {
		return BookingType{}, validation("Some fields need attention.", map[string]any{"bookingTypeCode": "choose an active booking config"})
	}
	if err != nil {
		return BookingType{}, err
	}
	if row.Name == nil || row.AllowVendorBidding == nil {
		return BookingType{}, validation("Some fields need attention.", map[string]any{"bookingTypeCode": "this booking config has incomplete settings"})
	}
	return row, nil
}
