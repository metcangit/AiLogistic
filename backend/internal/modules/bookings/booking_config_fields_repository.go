package bookings

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
)

const bookingConfigFieldColumns = "id::text, code, name, setting_key, created_by, updated_by, created_at, updated_at"

func scanBookingConfigField(row pgx.Row) (BookingConfigField, error) {
	var f BookingConfigField
	if err := row.Scan(&f.ID, &f.Code, &f.Name, &f.SettingKey, &f.CreatedBy, &f.UpdatedBy, &f.CreatedAt, &f.UpdatedAt); err != nil {
		return BookingConfigField{}, fmt.Errorf("scan booking config field: %w", err)
	}
	f.CreatedAt, f.UpdatedAt = f.CreatedAt.UTC(), f.UpdatedAt.UTC()
	return f, nil
}

func (r *Repository) listBookingConfigFields(ctx context.Context) ([]BookingConfigField, error) {
	rows, err := r.db(ctx).Query(ctx, "SELECT "+bookingConfigFieldColumns+
		" FROM booking_config_fields ORDER BY (setting_key IS NULL), lower(name), code")
	if err != nil {
		return nil, fmt.Errorf("list booking config fields: %w", err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (BookingConfigField, error) { return scanBookingConfigField(row) })
}

func (r *Repository) createBookingConfigField(ctx context.Context, name, actor string) (BookingConfigField, error) {
	return scanBookingConfigField(r.db(ctx).QueryRow(ctx, `
		INSERT INTO booking_config_fields (name, created_by, updated_by)
		VALUES ($1, NULLIF($2, ''), NULLIF($2, '')) RETURNING `+bookingConfigFieldColumns, name, actor))
}

func (r *Repository) updateBookingConfigField(ctx context.Context, code, name, actor string) (BookingConfigField, error) {
	return scanBookingConfigField(r.db(ctx).QueryRow(ctx, `
		UPDATE booking_config_fields SET name = $2, updated_by = NULLIF($3, ''), updated_at = statement_timestamp()
		WHERE code = $1 AND setting_key IS NULL RETURNING `+bookingConfigFieldColumns, code, name, actor))
}

func (r *Repository) lockCustomBookingConfigFields(ctx context.Context, codes []string) (int, error) {
	rows, err := r.db(ctx).Query(ctx, `SELECT code FROM booking_config_fields
		WHERE code = ANY($1) AND setting_key IS NULL ORDER BY code FOR SHARE`, codes)
	if err != nil {
		return 0, fmt.Errorf("validate custom booking config fields: %w", err)
	}
	locked, err := pgx.CollectRows(rows, pgx.RowTo[string])
	return len(locked), err
}

func (r *Repository) lockCustomBookingConfigField(ctx context.Context, code string) error {
	var locked string
	return r.db(ctx).QueryRow(ctx, `SELECT code FROM booking_config_fields
		WHERE code = $1 AND setting_key IS NULL FOR UPDATE`, code).Scan(&locked)
}

func (r *Repository) bookingConfigFieldInUse(ctx context.Context, code string) (bool, error) {
	var used bool
	err := r.db(ctx).QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM booking_types WHERE custom_settings ? $1)`, code).Scan(&used)
	return used, err
}

func (r *Repository) deleteBookingConfigField(ctx context.Context, code string) error {
	var deleted string
	return r.db(ctx).QueryRow(ctx, `DELETE FROM booking_config_fields
		WHERE code = $1 AND setting_key IS NULL RETURNING code`, code).Scan(&deleted)
}
