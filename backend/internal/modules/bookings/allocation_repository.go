package bookings

import (
	"context"

	"github.com/jackc/pgx/v5"
	"logistics/internal/database"
)

const allocationRuleColumns = `id::text, code, name, strategy, min_accepted_bids, rate_ceiling_percent,
	require_remarks_on_override, fallback_to_next_ranked, vehicle_type_code, origin_branch_code, destination_branch_code,
	customer_code, priority, is_default, is_active, created_by, updated_by, created_at, updated_at`

func scanAllocationRule(row pgx.Row) (AllocationRule, error) {
	var r AllocationRule
	err := row.Scan(&r.ID, &r.Code, &r.Name, &r.Strategy, &r.MinAcceptedBids, &r.RateCeilingPercent, &r.RequireRemarksOnOverride,
		&r.FallbackToNextRanked, &r.VehicleTypeCode, &r.OriginBranchCode, &r.DestinationBranchCode, &r.CustomerCode, &r.Priority,
		&r.IsDefault, &r.IsActive, &r.CreatedBy, &r.UpdatedBy, &r.CreatedAt, &r.UpdatedAt)
	r.CreatedAt, r.UpdatedAt = r.CreatedAt.UTC(), r.UpdatedAt.UTC()
	return r, err
}

func (r *Repository) listAllocationRules(ctx context.Context) ([]AllocationRule, error) {
	rows, err := r.db(ctx).Query(ctx, "SELECT "+allocationRuleColumns+
		" FROM bid_allocation_rules ORDER BY priority NULLS LAST, code")
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (AllocationRule, error) { return scanAllocationRule(row) })
}

func (r *Repository) allocationRule(ctx context.Context, code string) (AllocationRule, error) {
	return scanAllocationRule(r.db(ctx).QueryRow(ctx, "SELECT "+allocationRuleColumns+" FROM bid_allocation_rules WHERE code = $1", code))
}

func (r *Repository) matchAllocationRule(ctx context.Context, in CreateRequestInput) (AllocationRule, error) {
	return scanAllocationRule(r.db(ctx).QueryRow(ctx, "SELECT "+allocationRuleColumns+`
		FROM bid_allocation_rules WHERE is_active IS TRUE
		AND (vehicle_type_code IS NULL OR vehicle_type_code = $1)
		AND (origin_branch_code IS NULL OR origin_branch_code = $2)
		AND (destination_branch_code IS NULL OR destination_branch_code = $3)
		AND (customer_code IS NULL OR customer_code = $4)
		AND (is_default IS TRUE OR num_nonnulls(vehicle_type_code, origin_branch_code, destination_branch_code, customer_code) > 0)
		ORDER BY num_nonnulls(vehicle_type_code, origin_branch_code, destination_branch_code, customer_code) DESC,
			priority ASC NULLS LAST, code
		LIMIT 1`, in.VehicleTypeCode, in.OriginBranchCode, in.DestinationBranchCode, in.CustomerCode))
}

func (r *Repository) lockAllocationRuleWrites(ctx context.Context) error {
	tx, err := database.Transaction(ctx)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, "LOCK TABLE bid_allocation_rules IN SHARE ROW EXCLUSIVE MODE")
	return err
}

func (r *Repository) demoteOtherAllocationDefaults(ctx context.Context, code, actor string) error {
	tx, err := database.Transaction(ctx)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE bid_allocation_rules SET is_default = false, updated_by = NULLIF($2, ''),
		updated_at = statement_timestamp() WHERE code <> $1 AND is_default IS TRUE AND is_active IS TRUE`, code, actor)
	return err
}

func (r *Repository) saveAllocationRule(ctx context.Context, code string, in AllocationRuleInput, actor string) (AllocationRule, error) {
	args := []any{in.Name, in.Strategy, in.MinAcceptedBids, in.RateCeilingPercent, in.RequireRemarksOnOverride,
		in.FallbackToNextRanked, in.VehicleTypeCode, in.OriginBranchCode, in.DestinationBranchCode, in.CustomerCode,
		in.Priority, in.IsDefault, in.IsActive, actor}
	if code == "" {
		return scanAllocationRule(r.db(ctx).QueryRow(ctx, `
			INSERT INTO bid_allocation_rules (name, strategy, min_accepted_bids, rate_ceiling_percent,
				require_remarks_on_override, fallback_to_next_ranked, vehicle_type_code, origin_branch_code, destination_branch_code,
				customer_code, priority, is_default, is_active, created_by, updated_by)
			VALUES ($1, $2, COALESCE($3, 1), $4, COALESCE($5, false), COALESCE($6, false), $7, $8, $9, $10,
				COALESCE($11, 1), COALESCE($12, false), COALESCE($13, true), NULLIF($14, ''), NULLIF($14, ''))
			RETURNING `+allocationRuleColumns, args...))
	}
	return scanAllocationRule(r.db(ctx).QueryRow(ctx, `
		UPDATE bid_allocation_rules SET name = $1, strategy = $2, min_accepted_bids = COALESCE($3, 1), rate_ceiling_percent = $4,
			require_remarks_on_override = COALESCE($5, false), fallback_to_next_ranked = COALESCE($6, false),
			vehicle_type_code = $7, origin_branch_code = $8, destination_branch_code = $9, customer_code = $10,
			priority = COALESCE($11, 1), is_default = COALESCE($12, is_default), is_active = COALESCE($13, is_active),
			updated_by = NULLIF($14, ''), updated_at = statement_timestamp()
		WHERE code = $15 RETURNING `+allocationRuleColumns, append(args, code)...))
}

func (r *Repository) deactivateAllocationRule(ctx context.Context, code, actor string) (AllocationRule, error) {
	return scanAllocationRule(r.db(ctx).QueryRow(ctx, `UPDATE bid_allocation_rules
		SET is_active = false, updated_by = NULLIF($2, ''), updated_at = statement_timestamp()
		WHERE code = $1 RETURNING `+allocationRuleColumns, code, actor))
}

const allocationColumns = `id::text, code, booking_request_code, booking_bid_code, allocation_rule_code,
	allocation_type, rank_at_award, rate, base_rate, is_override, remarks, allocated_by, allocated_at,
	status, created_by, updated_by, created_at, updated_at`

func scanAllocation(row pgx.Row) (BidAllocation, error) {
	var a BidAllocation
	err := row.Scan(&a.ID, &a.Code, &a.BookingRequestCode, &a.BookingBidCode, &a.AllocationRuleCode, &a.AllocationType,
		&a.RankAtAward, &a.Rate, &a.BaseRate, &a.IsOverride, &a.Remarks, &a.AllocatedBy, &a.AllocatedAt,
		&a.Status, &a.CreatedBy, &a.UpdatedBy, &a.CreatedAt, &a.UpdatedAt)
	a.CreatedAt, a.UpdatedAt = a.CreatedAt.UTC(), a.UpdatedAt.UTC()
	utc(a.AllocatedAt)
	return a, err
}

func (r *Repository) listAllocations(ctx context.Context, requestCode string) ([]BidAllocation, error) {
	rows, err := r.db(ctx).Query(ctx, "SELECT "+allocationColumns+
		" FROM booking_bid_allocations WHERE booking_request_code = $1 ORDER BY allocated_at DESC NULLS LAST, code DESC", requestCode)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (BidAllocation, error) { return scanAllocation(row) })
}

func (r *Repository) activeAllocation(ctx context.Context, requestCode string) (BidAllocation, error) {
	return scanAllocation(r.db(ctx).QueryRow(ctx, "SELECT "+allocationColumns+
		" FROM booking_bid_allocations WHERE booking_request_code = $1 AND status = 'ACTIVE'", requestCode))
}

func (r *Repository) insertAllocation(ctx context.Context, a BidAllocation) error {
	tx, err := database.Transaction(ctx)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO booking_bid_allocations (booking_request_code, booking_bid_code, allocation_rule_code,
		allocation_type, rank_at_award, rate, base_rate, is_override, remarks, allocated_by, allocated_at,
		status, created_by, updated_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, 'ACTIVE', $10, $10)`,
		a.BookingRequestCode, a.BookingBidCode, a.AllocationRuleCode, a.AllocationType, a.RankAtAward, a.Rate,
		a.BaseRate, a.IsOverride, a.Remarks, a.AllocatedBy, a.AllocatedAt)
	return err
}

func (r *Repository) supersedeAllocation(ctx context.Context, requestCode, actor string) error {
	tx, err := database.Transaction(ctx)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE booking_bid_allocations SET status = 'SUPERSEDED', updated_by = NULLIF($2, ''),
		updated_at = statement_timestamp() WHERE booking_request_code = $1 AND status = 'ACTIVE'`, requestCode, actor)
	return err
}

func (r *Repository) nextDueAllocation(ctx context.Context, exclude []string, dispatcher *string) (request, bool, error) {
	q, err := scanRequest(r.db(ctx).QueryRow(ctx, "SELECT "+requestColumns+` FROM booking_requests
		WHERE status_code = status_code_of('BR_VEHICLE_INFO_PENDING') AND vehicle_info_due_at <= statement_timestamp()
		AND EXISTS (SELECT 1 FROM booking_bid_allocations a JOIN bid_allocation_rules ar ON ar.code = a.allocation_rule_code
			WHERE a.booking_request_code = booking_requests.code AND a.status = 'ACTIVE' AND ar.fallback_to_next_ranked IS TRUE)
		AND NOT (code = ANY(COALESCE($1::text[], ARRAY[]::text[]))) AND `+dispatcherOriginScope("booking_requests.origin_branch_code", "$2")+
		" ORDER BY vehicle_info_due_at, code LIMIT 1 FOR UPDATE SKIP LOCKED", exclude, dispatcher))
	if isNoRows(err) {
		return request{}, false, nil
	}
	return q, err == nil, err
}
