package bookings

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
)

const bookingTypeColumns = `id::text, code, name, allow_vendor_bidding, is_active, custom_settings,
	max_bid_responses, support_bidding, created_by, updated_by, created_at, updated_at`

func scanBookingType(row pgx.Row) (BookingType, error) {
	var t BookingType
	if err := row.Scan(&t.ID, &t.Code, &t.Name, &t.AllowVendorBidding, &t.IsActive, &t.CustomSettings,
		&t.MaxBidResponses, &t.SupportBidding, &t.CreatedBy, &t.UpdatedBy, &t.CreatedAt, &t.UpdatedAt); err != nil {
		return BookingType{}, fmt.Errorf("scan booking type: %w", err)
	}
	t.CreatedAt, t.UpdatedAt = t.CreatedAt.UTC(), t.UpdatedAt.UTC()
	return t, nil
}

func (r *Repository) listBookingTypes(ctx context.Context, activeOnly bool) ([]BookingType, error) {
	rows, err := r.db(ctx).Query(ctx, "SELECT "+bookingTypeColumns+
		" FROM booking_types WHERE NOT $1::boolean OR is_active IS TRUE ORDER BY lower(name), code", activeOnly)
	if err != nil {
		return nil, fmt.Errorf("list booking types: %w", err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (BookingType, error) { return scanBookingType(row) })
}

func (r *Repository) lockActiveBookingType(ctx context.Context, code string) (BookingType, error) {
	return scanBookingType(r.db(ctx).QueryRow(ctx, "SELECT "+bookingTypeColumns+
		" FROM booking_types WHERE code = $1 AND is_active IS TRUE FOR SHARE", code))
}

// bookingType reads an active booking type without locking it, to fill request defaults before validation.
func (r *Repository) bookingType(ctx context.Context, code string) (BookingType, error) {
	return scanBookingType(r.db(ctx).QueryRow(ctx, "SELECT "+bookingTypeColumns+
		" FROM booking_types WHERE code = $1 AND is_active IS TRUE", code))
}

func (r *Repository) saveBookingType(ctx context.Context, code string, in BookingTypeInput, actor string) (BookingType, error) {
	d := in.RequestDefaults
	var settings any
	if in.CustomSettings != nil {
		settings = in.CustomSettings
	}
	if code == "" {
		return scanBookingType(r.db(ctx).QueryRow(ctx, `
			INSERT INTO booking_types (name, allow_vendor_bidding, is_active, custom_settings, created_by, updated_by,
				allocation_mode, max_bid_responses, support_bidding)
			VALUES ($1, COALESCE($2, true), COALESCE($3, true), COALESCE($4, '{}'::jsonb), NULLIF($5, ''), NULLIF($5, ''),
				CASE WHEN COALESCE($2, true) THEN 'ACCEPT_WITH_RATE' ELSE 'ACCEPT_ONLY' END, $6, COALESCE($7, true))
			RETURNING `+bookingTypeColumns, in.Name, in.AllowVendorBidding, in.IsActive, settings, actor, d.MaxBidResponses, in.SupportBidding))
	}
	return scanBookingType(r.db(ctx).QueryRow(ctx, `
		UPDATE booking_types SET name = $1, allow_vendor_bidding = COALESCE($2, allow_vendor_bidding),
			is_active = COALESCE($3, is_active), custom_settings = COALESCE($4, custom_settings),
			updated_by = NULLIF($5, ''), updated_at = statement_timestamp(),
			allocation_mode = CASE WHEN COALESCE($2, allow_vendor_bidding) THEN 'ACCEPT_WITH_RATE' ELSE 'ACCEPT_ONLY' END,
			max_bid_responses = $7, support_bidding = COALESCE($8, support_bidding),
			-- No longer set per type: cleared when a booking type is saved.
			approval_mode = NULL, request_expiry_min = NULL, bid_expiry_min = NULL,
			vehicle_details_required = NULL, vehicle_details_due_hours = NULL
		WHERE code = $6 RETURNING `+bookingTypeColumns, in.Name, in.AllowVendorBidding, in.IsActive, settings, actor, code, d.MaxBidResponses, in.SupportBidding))
}
