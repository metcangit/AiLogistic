package bookings

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
)

const bookingTypeColumns = `id::text, code, name, allow_vendor_bidding, is_active, custom_settings,
	approval_mode, max_bid_responses, request_expiry_min, bid_expiry_min, vehicle_details_required, vehicle_details_due_hours,
	created_by, updated_by, created_at, updated_at`

func scanBookingType(row pgx.Row) (BookingType, error) {
	var t BookingType
	if err := row.Scan(&t.ID, &t.Code, &t.Name, &t.AllowVendorBidding, &t.IsActive, &t.CustomSettings,
		&t.ApprovalMode, &t.MaxBidResponses, &t.RequestExpiryMin, &t.BidExpiryMin, &t.VehicleDetailsRequired, &t.VehicleDetailsDueHours,
		&t.CreatedBy, &t.UpdatedBy, &t.CreatedAt, &t.UpdatedAt); err != nil {
		return BookingType{}, fmt.Errorf("scan booking config: %w", err)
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

// bookingType reads an active config without locking it, to fill request defaults before validation.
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
				allocation_mode, approval_mode, max_bid_responses, request_expiry_min, bid_expiry_min, vehicle_details_required, vehicle_details_due_hours)
			VALUES ($1, $2, COALESCE($3, true), COALESCE($4, '{}'::jsonb), NULLIF($5, ''), NULLIF($5, ''),
				CASE WHEN $2 THEN 'ACCEPT_WITH_RATE' ELSE 'ACCEPT_ONLY' END, $6, $7, $8, $9, $10, $11)
			RETURNING `+bookingTypeColumns, in.Name, in.AllowVendorBidding, in.IsActive, settings, actor,
			d.ApprovalMode, d.MaxBidResponses, d.RequestExpiryMin, d.BidExpiryMin, d.VehicleDetailsRequired, d.VehicleDetailsDueHours))
	}
	return scanBookingType(r.db(ctx).QueryRow(ctx, `
		UPDATE booking_types SET name = $1, allow_vendor_bidding = $2,
			is_active = COALESCE($3, is_active), custom_settings = COALESCE($4, custom_settings),
			updated_by = NULLIF($5, ''), updated_at = statement_timestamp(),
			allocation_mode = CASE WHEN $2 THEN 'ACCEPT_WITH_RATE' ELSE 'ACCEPT_ONLY' END,
			approval_mode = $7, max_bid_responses = $8, request_expiry_min = $9, bid_expiry_min = $10,
			vehicle_details_required = $11, vehicle_details_due_hours = $12
		WHERE code = $6 RETURNING `+bookingTypeColumns, in.Name, in.AllowVendorBidding, in.IsActive, settings, actor, code,
		d.ApprovalMode, d.MaxBidResponses, d.RequestExpiryMin, d.BidExpiryMin, d.VehicleDetailsRequired, d.VehicleDetailsDueHours))
}
