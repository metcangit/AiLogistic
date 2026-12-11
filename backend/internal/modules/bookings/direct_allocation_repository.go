package bookings

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

func (r *Repository) lockAssignmentCarrier(ctx context.Context, code string) error {
	var carrier string
	return r.db(ctx).QueryRow(ctx, "SELECT code FROM carriers WHERE code = $1 AND is_active IS TRUE FOR NO KEY UPDATE", code).Scan(&carrier)
}

func (r *Repository) allocationCarrierNames(ctx context.Context, codes []string) ([]AllocationCarrier, error) {
	rows, err := r.db(ctx).Query(ctx, `SELECT code, name FROM carriers WHERE code = ANY($1) ORDER BY lower(name), code`, codes)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (AllocationCarrier, error) {
		var c AllocationCarrier
		err := row.Scan(&c.Code, &c.Name)
		return c, err
	})
}

// The vendor inbox and confirmation flow use this approved assignment record. It never enters bidding.
func (r *Repository) insertApprovedAssignment(ctx context.Context, q request, carrier, actor string, now time.Time) (bid, error) {
	return scanBid(r.db(ctx).QueryRow(ctx, `INSERT INTO booking_bids (booking_request_code, vendor_code, status_code,
		rate, response_count, is_approved, approved_at, approved_by, version, created_by, updated_by)
		VALUES ($1, $2, status_code_of('BB_APPROVED'), $3, 0, true, $4, NULLIF($5, ''), 1, NULLIF($5, ''), NULLIF($5, ''))
		RETURNING `+bidColumns, q.Code, carrier, q.BaseRate, now, actor))
}
