package bookings

import (
	"context"
	"encoding/json"
	"fmt"
	"logistics/internal/shared/money"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"logistics/internal/database"
)

type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository { return &Repository{pool: pool} }

type dbtx interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
}

func (r *Repository) db(ctx context.Context) dbtx {
	if tx, err := database.Transaction(ctx); err == nil {
		return tx
	}
	return r.pool
}

func (r *Repository) inTx(ctx context.Context, run func(context.Context) error) error {
	if _, err := database.Transaction(ctx); err == nil {
		return database.InSavepoint(ctx, run)
	}
	return database.InTransaction(ctx, r.pool, run)
}

// Status columns hold statuses.code (STS-…), as in the database design. The API and the state machine
// use the contract's names (BR_PENDING_BID, …): writes go through status_code_of(name) and reads
// through status_name(code), both defined in migration 000011.

// statusIn matches a status column against named statuses of one type.
func statusIn(column, statusType string, names ...string) string {
	return column + " IN (SELECT code FROM statuses WHERE type = '" + statusType + "' AND name IN ('" + strings.Join(names, "','") + "'))"
}

// acceptedLike are the bid statuses that count as "this vendor said yes".
var acceptedLike = func(column string) string {
	return statusIn(column, "BOOKING_BID", BBAccepted, BBApproved, BBConfirmed)
}

// ---- request rows ----

const requestColumns = `code, origin_branch_code, destination_branch_code, customer_code, vehicle_type_code,
	appointment_time, delivery_time, base_rate, bid_mode, max_bid_responses, approval_mode, expiry_in_min, expiry_datetime,
	current_priority, vehicle_info_due_at, status_name(status_code), version, additional_data, created_by, created_at,
	booking_type_code, booking_type_name, bid_expiry_in_min, vehicle_details_required, vehicle_details_due_hours,
	customer_name, special_instructions, allocation_rule_code, bid_broadcast_mode, support_bidding`

func scanRequest(row pgx.Row) (request, error) {
	var q request
	err := row.Scan(&q.Code, &q.OriginBranchCode, &q.DestinationBranchCode, &q.CustomerCode, &q.VehicleTypeCode,
		&q.AppointmentTime, &q.DeliveryTime, &q.BaseRate, &q.BidMode, &q.MaxBidResponses, &q.ApprovalMode, &q.ExpiryInMin, &q.ExpiryDatetime,
		&q.CurrentPriority, &q.VehicleInfoDueAt, &q.StatusCode, &q.Version, &q.AdditionalData, &q.CreatedBy, &q.CreatedAt,
		&q.BookingTypeCode, &q.BookingTypeName, &q.BidExpiryInMin, &q.VehicleDetailsRequired, &q.VehicleDetailsDueHours,
		&q.CustomerName, &q.SpecialInstructions, &q.AllocationRuleCode, &q.BidBroadcastMode, &q.SupportBidding)
	if err != nil {
		return request{}, fmt.Errorf("scan booking request: %w", err)
	}
	return q, nil
}

func (r *Repository) insertRequest(ctx context.Context, q request, actor string) (string, error) {
	var code string
	err := r.db(ctx).QueryRow(ctx, `
		INSERT INTO booking_requests (origin_branch_code, destination_branch_code, customer_code, vehicle_type_code,
			appointment_time, delivery_time, base_rate, bid_mode, max_bid_responses, approval_mode, expiry_in_min, expiry_datetime,
			current_priority, status_code, version, additional_data, created_by, updated_by, created_at, updated_at,
			booking_type_code, booking_type_name, bid_expiry_in_min, vehicle_details_required, vehicle_details_due_hours,
			customer_name, special_instructions, allocation_rule_code, bid_broadcast_mode, support_bidding)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, status_code_of($14), 1, $15, NULLIF($16, ''), NULLIF($16, ''),
			statement_timestamp(), statement_timestamp(), $17, $18, $19, $20, $21, $22, $23, $24, $25, COALESCE($26, true))
		RETURNING code`,
		q.OriginBranchCode, q.DestinationBranchCode, q.CustomerCode, q.VehicleTypeCode, q.AppointmentTime, q.DeliveryTime,
		q.BaseRate, q.BidMode, q.MaxBidResponses, q.ApprovalMode, q.ExpiryInMin, q.ExpiryDatetime, q.CurrentPriority,
		q.StatusCode, nullJSON(q.AdditionalData), actor, q.BookingTypeCode, q.BookingTypeName, q.BidExpiryInMin,
		q.VehicleDetailsRequired, q.VehicleDetailsDueHours, q.CustomerName, q.SpecialInstructions, q.AllocationRuleCode, q.BidBroadcastMode, q.SupportBidding).Scan(&code)
	if err != nil {
		return "", fmt.Errorf("insert booking request: %w", err)
	}
	return code, nil
}

func (r *Repository) getRequest(ctx context.Context, code string, lock bool) (request, error) {
	sql := "SELECT " + requestColumns + " FROM booking_requests WHERE code = $1"
	if lock {
		sql += " FOR UPDATE"
	}
	return scanRequest(r.db(ctx).QueryRow(ctx, sql, code))
}

// setCurrentPriority records which priority group the request is asking now.
func (r *Repository) setCurrentPriority(ctx context.Context, code string, priority int, actor string) error {
	tx, err := database.Transaction(ctx)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE booking_requests SET current_priority = $2, version = COALESCE(version, 0) + 1,
		updated_by = NULLIF($3, ''), updated_at = statement_timestamp() WHERE code = $1`, code, priority, actor); err != nil {
		return fmt.Errorf("update request priority: %w", err)
	}
	return nil
}

// setRequestStatus moves the request and bumps its version. vehicleInfoDueAt is only written when given.
func (r *Repository) setRequestStatus(ctx context.Context, code, status, actor string, vehicleInfoDueAt *time.Time) error {
	tx, err := database.Transaction(ctx)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
		UPDATE booking_requests SET status_code = status_code_of($2), version = COALESCE(version, 0) + 1,
			vehicle_info_due_at = COALESCE($4, vehicle_info_due_at),
			updated_by = NULLIF($3, ''), updated_at = statement_timestamp()
		WHERE code = $1`, code, status, actor, vehicleInfoDueAt)
	if err != nil {
		return fmt.Errorf("update booking request status: %w", err)
	}
	return nil
}

// setExpiryReason records why a request (or, with bid set, an offer) closed without a booking.
func (r *Repository) setExpiryReason(ctx context.Context, table, code string, reason *string) error {
	if reason == nil {
		return nil
	}
	tx, err := database.Transaction(ctx)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "UPDATE "+table+" SET expiry_reason_code = $2 WHERE code = $1", code, *reason); err != nil {
		return fmt.Errorf("record expiry reason: %w", err)
	}
	return nil
}

// updateTerms writes the editable terms of a request and bumps its version.
func (r *Repository) updateTerms(ctx context.Context, q request, actor string) error {
	tx, err := database.Transaction(ctx)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE booking_requests SET appointment_time = $2, delivery_time = $3, base_rate = $4, approval_mode = $5,
		version = COALESCE(version, 0) + 1, updated_by = NULLIF($6, ''), updated_at = statement_timestamp(), allocation_rule_code = $7 WHERE code = $1`,
		q.Code, q.AppointmentTime, q.DeliveryTime, q.BaseRate, q.ApprovalMode, actor, q.AllocationRuleCode); err != nil {
		return fmt.Errorf("update booking request terms: %w", err)
	}
	return nil
}

// ---- request views (with names and counts for the board) ----

var requestViewSelect = `SELECT r.code, r.origin_branch_code, ob.name, r.destination_branch_code, dbr.name,
	r.customer_code, COALESCE(cu.full_name, r.customer_name), r.vehicle_type_code, vt.name, r.appointment_time, r.delivery_time, r.base_rate,
	r.bid_mode, r.max_bid_responses, r.approval_mode, r.expiry_in_min, r.expiry_datetime, r.current_priority, r.vehicle_info_due_at, status_name(r.status_code), r.version,
	r.created_by, r.created_at, r.additional_data, r.booking_type_code, r.booking_type_name, r.bid_expiry_in_min,
	r.vehicle_details_required, r.vehicle_details_due_hours, r.special_instructions, r.allocation_rule_code, (SELECT name FROM bid_allocation_rules ar WHERE ar.code = r.allocation_rule_code),
	(SELECT trunc(r.base_rate * ar.rate_ceiling_percent / 100, 2) FROM bid_allocation_rules ar WHERE ar.code = r.allocation_rule_code), r.bid_broadcast_mode, r.support_bidding, r.expiry_reason_code,
	(SELECT name FROM bid_expiry_reasons er WHERE er.code = r.expiry_reason_code),
	(SELECT count(*) FROM booking_bids b WHERE b.booking_request_code = r.code)::int,
	(SELECT count(*) FROM booking_bids b WHERE b.booking_request_code = r.code AND ` + acceptedLike("b.status_code") + `)::int,
	(SELECT min(b.rate) FROM booking_bids b WHERE b.booking_request_code = r.code AND ` + acceptedLike("b.status_code") + `)
	FROM booking_requests r
	LEFT JOIN branches ob ON ob.code = r.origin_branch_code
	LEFT JOIN branches dbr ON dbr.code = r.destination_branch_code
	LEFT JOIN users cu ON cu.code = r.customer_code
	LEFT JOIN vehicle_types vt ON vt.code = r.vehicle_type_code`

func scanRequestView(row pgx.Row) (BookingRequest, error) {
	var v BookingRequest
	var bidCount, acceptedCount int
	err := row.Scan(&v.Code, &v.OriginBranchCode, &v.OriginBranchName, &v.DestinationBranchCode, &v.DestinationBranchName,
		&v.CustomerCode, &v.CustomerName, &v.VehicleTypeCode, &v.VehicleTypeName, &v.AppointmentTime, &v.DeliveryTime, &v.BaseRate,
		&v.BidMode, &v.MaxBidResponses, &v.ApprovalMode, &v.ExpiryInMin, &v.ExpiryDatetime, &v.CurrentPriority, &v.VehicleInfoDueAt, &v.StatusCode, &v.Version,
		&v.CreatedBy, &v.CreatedAt, &v.AdditionalData, &v.BookingTypeCode, &v.BookingTypeName, &v.BidExpiryInMin,
		&v.VehicleDetailsRequired, &v.VehicleDetailsDueHours, &v.SpecialInstructions, &v.AllocationRuleCode, &v.AllocationRuleName, &v.MaxRate, &v.BidBroadcastMode, &v.SupportBidding, &v.ExpiryReasonCode, &v.ExpiryReasonName, &bidCount, &acceptedCount, &v.BestRate)
	if err != nil {
		return BookingRequest{}, fmt.Errorf("scan booking request view: %w", err)
	}
	v.BidCount, v.AcceptedCount = &bidCount, &acceptedCount
	v.BidExpiresAt = v.ExpiryDatetime
	utc(v.AppointmentTime, v.DeliveryTime, v.ExpiryDatetime, v.VehicleInfoDueAt, v.CreatedAt)
	return v, nil
}

// dispatcherOriginScope limits a query to active origin assignments when a dispatcher is supplied.
func dispatcherOriginScope(origin, dispatcher string) string {
	return "(" + dispatcher + "::text IS NULL OR EXISTS (SELECT 1 FROM user_branches ub " +
		"JOIN branches branch ON branch.code = ub.branch_code AND branch.is_active IS TRUE " +
		"WHERE ub.user_code = " + dispatcher + " AND ub.branch_code = " + origin + "))"
}

func (r *Repository) dispatcherAssignedOrigin(ctx context.Context, dispatcher, origin string, lock bool) (bool, error) {
	query := `SELECT 1 FROM user_branches ub
		JOIN branches branch ON branch.code = ub.branch_code AND branch.is_active IS TRUE
		WHERE ub.user_code = $1 AND ub.branch_code = $2`
	if lock {
		query += " FOR SHARE OF ub, branch"
	}
	var matched int
	err := r.db(ctx).QueryRow(ctx, query, dispatcher, origin).Scan(&matched)
	if isNoRows(err) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("check dispatcher origin assignment: %w", err)
	}
	return true, nil
}

func (r *Repository) requestView(ctx context.Context, code string, dispatcher *string) (BookingRequest, error) {
	return scanRequestView(r.db(ctx).QueryRow(ctx, requestViewSelect+" WHERE r.code = $1 AND "+
		dispatcherOriginScope("r.origin_branch_code", "$2"), code, dispatcher))
}

func (r *Repository) listRequests(ctx context.Context, f ListFilter, dispatcher *string) ([]BookingRequest, int, error) {
	where, args := []string{dispatcherOriginScope("r.origin_branch_code", "$1")}, []any{dispatcher}
	add := func(cond string, v any) { args = append(args, v); where = append(where, fmt.Sprintf(cond, len(args))) }
	if f.Status != "" {
		add("r.status_code = status_code_of($%d)", f.Status)
	}
	switch f.StatusGroup {
	case "OPEN":
		where = append(where, statusIn("r.status_code", "BOOKING_REQUEST", BRPendingAllocation, BRPendingBID, BRPendingApproval, BRVehicleInfoPending))
	case "CLOSED":
		where = append(where, statusIn("r.status_code", "BOOKING_REQUEST", BRRejected, BRExpired, BRCancelled))
	}
	if f.VehicleTypeCode != "" {
		add("r.vehicle_type_code = $%d", f.VehicleTypeCode)
	}
	if f.OriginBranchCode != "" {
		add("r.origin_branch_code = $%d", f.OriginBranchCode)
	}
	if f.DestinationBranchCode != "" {
		add("r.destination_branch_code = $%d", f.DestinationBranchCode)
	}
	switch f.BookingTypeCode {
	case "":
	case "NONE":
		where = append(where, "r.booking_type_code IS NULL")
	default:
		add("r.booking_type_code = $%d", f.BookingTypeCode)
	}
	if f.Customer != "" {
		add("lower(COALESCE(cu.full_name, r.customer_name, '')) LIKE $%d", "%"+likeEscape(strings.ToLower(f.Customer))+"%")
	}
	// Pickup dates are days in India time, as the screens show them.
	if f.PickupFrom != "" {
		add("r.appointment_time >= ($%d::date::timestamp AT TIME ZONE 'Asia/Kolkata')", f.PickupFrom)
	}
	if f.PickupTo != "" {
		add("r.appointment_time < (($%d::date + 1)::timestamp AT TIME ZONE 'Asia/Kolkata')", f.PickupTo)
	}
	if f.Q != "" {
		args = append(args, "%"+likeEscape(strings.ToLower(f.Q))+"%")
		n := len(args)
		where = append(where, fmt.Sprintf("(lower(r.code) LIKE $%d OR lower(ob.name) LIKE $%d OR lower(dbr.name) LIKE $%d OR lower(COALESCE(cu.full_name, r.customer_name, '')) LIKE $%d)", n, n, n, n))
	}
	cond := " WHERE " + strings.Join(where, " AND ")
	var total int
	countSQL := `SELECT count(*) FROM booking_requests r LEFT JOIN branches ob ON ob.code = r.origin_branch_code
		LEFT JOIN branches dbr ON dbr.code = r.destination_branch_code LEFT JOIN users cu ON cu.code = r.customer_code` + cond
	if err := r.db(ctx).QueryRow(ctx, countSQL, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count booking requests: %w", err)
	}
	args = append(args, f.PageSize, (f.Page-1)*f.PageSize)
	rows, err := r.db(ctx).Query(ctx, requestViewSelect+cond+fmt.Sprintf(" ORDER BY r.created_at DESC, r.code DESC LIMIT $%d OFFSET $%d", len(args)-1, len(args)), args...)
	if err != nil {
		return nil, 0, fmt.Errorf("query booking requests: %w", err)
	}
	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (BookingRequest, error) { return scanRequestView(row) })
	return list, total, err
}

func (r *Repository) summary(ctx context.Context, dispatcher *string) (map[string]int, error) {
	out := map[string]int{"ALL": 0, BRPendingAllocation: 0, BRPendingBID: 0, BRPendingApproval: 0, BRVehicleInfoPending: 0, BRConfirmed: 0, "CLOSED": 0}
	rows, err := r.db(ctx).Query(ctx, "SELECT status_name(status_code), count(*)::int FROM booking_requests r WHERE "+
		dispatcherOriginScope("r.origin_branch_code", "$1")+" GROUP BY 1", dispatcher)
	if err != nil {
		return nil, fmt.Errorf("summarise booking requests: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var status *string
		var n int
		if err := rows.Scan(&status, &n); err != nil {
			return nil, fmt.Errorf("scan summary: %w", err)
		}
		out["ALL"] += n
		s := deref(status)
		switch s {
		case BRRejected, BRExpired, BRCancelled:
			out["CLOSED"] += n
		default:
			if _, ok := out[s]; ok {
				out[s] += n
			}
		}
	}
	return out, rows.Err()
}

// ---- bids ----

const bidColumns = `code, booking_request_code, vendor_code, status_name(status_code), vehicle_code, driver_code, helper_driver_code,
	rate, rank, response_count, is_approved, approved_by, approved_at, responded_at, expiry_in_min, expiry_datetime, priority, version`

func scanBid(row pgx.Row) (bid, error) {
	var b bid
	err := row.Scan(&b.Code, &b.BookingRequestCode, &b.VendorCode, &b.StatusCode, &b.VehicleCode, &b.DriverCode, &b.HelperDriverCode,
		&b.Rate, &b.Rank, &b.ResponseCount, &b.IsApproved, &b.ApprovedBy, &b.ApprovedAt, &b.RespondedAt,
		&b.ExpiryInMin, &b.ExpiryDatetime, &b.Priority, &b.Version)
	if err != nil {
		return bid{}, fmt.Errorf("scan booking bid: %w", err)
	}
	return b, nil
}

// insertBid sends a bid to one vendor at a priority; it stays open for expiryInMin minutes (until expiresAt).
func (r *Repository) insertBid(ctx context.Context, requestCode, vendorCode string, priority, expiryInMin int, expiresAt time.Time, actor string) (string, error) {
	var code string
	err := r.db(ctx).QueryRow(ctx, `
		INSERT INTO booking_bids (booking_request_code, vendor_code, status_code, response_count, is_approved, version,
			priority, expiry_in_min, expiry_datetime, created_by, updated_by, created_at, updated_at)
		VALUES ($1, $2, status_code_of('BB_PENDING'), 0, false, 1, $4, $5, $6, NULLIF($3, ''), NULLIF($3, ''), statement_timestamp(), statement_timestamp())
		RETURNING code`, requestCode, vendorCode, actor, priority, expiryInMin, expiresAt).Scan(&code)
	if err != nil {
		return "", fmt.Errorf("insert booking bid: %w", err)
	}
	return code, nil
}

func (r *Repository) getBid(ctx context.Context, code string, lock bool) (bid, error) {
	sql := "SELECT " + bidColumns + " FROM booking_bids WHERE code = $1"
	if lock {
		sql += " FOR UPDATE"
	}
	return scanBid(r.db(ctx).QueryRow(ctx, sql, code))
}

// bidsOfRequest locks every bid of the request (always after the request row, so callers never deadlock).
func (r *Repository) bidsOfRequest(ctx context.Context, requestCode string, lock bool) ([]bid, error) {
	sql := "SELECT " + bidColumns + " FROM booking_bids WHERE booking_request_code = $1 ORDER BY code"
	if lock {
		sql += " FOR UPDATE"
	}
	rows, err := r.db(ctx).Query(ctx, sql, requestCode)
	if err != nil {
		return nil, fmt.Errorf("query bids of request: %w", err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (bid, error) { return scanBid(row) })
}

func (r *Repository) saveBid(ctx context.Context, b bid, actor string) error {
	tx, err := database.Transaction(ctx)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
		UPDATE booking_bids SET status_code = status_code_of($2), vehicle_code = $3, driver_code = $4, helper_driver_code = $5, rate = $6,
			rank = $7, response_count = $8, is_approved = $9, approved_by = $10, approved_at = $11, responded_at = $12,
			version = COALESCE(version, 0) + 1, updated_by = NULLIF($13, ''), updated_at = statement_timestamp()
		WHERE code = $1`,
		b.Code, b.StatusCode, b.VehicleCode, b.DriverCode, b.HelperDriverCode, b.Rate, b.Rank, b.ResponseCount,
		b.IsApproved, b.ApprovedBy, b.ApprovedAt, b.RespondedAt, actor)
	if err != nil {
		return fmt.Errorf("update booking bid: %w", err)
	}
	return nil
}

// saveVehicleDetails records the vehicle and driver that confirmed a bid. Fleet entries keep their code and a copy of
// the registration, name and phone as they are now; typed-in entries have no code.
func (r *Repository) saveVehicleDetails(ctx context.Context, b bid, in VehicleDetailsInput, typedVehicle bool, helper, actor string) error {
	tx, err := database.Transaction(ctx)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO booking_vehicle_details (booking_bid_code, booking_request_code, vendor_code,
			vehicle_source, vehicle_code, vehicle_number, driver_source, driver_code, driver_name, driver_phone,
			helper_driver_code, helper_driver_name, created_by, updated_by)
		SELECT $1, $2, $3,
			CASE WHEN $11 THEN 'MANUAL' ELSE 'FLEET' END, $4, COALESCE(v.registration_number, NULLIF($5::text, '')),
			CASE WHEN $6::text = '' THEN 'MANUAL' ELSE 'FLEET' END, NULLIF($6::text, ''), COALESCE(d.full_name, NULLIF($7::text, '')),
			COALESCE(NULLIF(d.phone, ''), NULLIF($8::text, '')),
			NULLIF($9::text, ''), hd.full_name, NULLIF($10, ''), NULLIF($10, '')
		FROM (SELECT 1) one
		LEFT JOIN vehicles v ON v.code = $4
		LEFT JOIN users d ON d.code = NULLIF($6::text, '')
		LEFT JOIN users hd ON hd.code = NULLIF($9::text, '')
		ON CONFLICT (booking_bid_code) DO UPDATE SET
			vehicle_source = EXCLUDED.vehicle_source, vehicle_code = EXCLUDED.vehicle_code, vehicle_number = EXCLUDED.vehicle_number,
			driver_source = EXCLUDED.driver_source, driver_code = EXCLUDED.driver_code, driver_name = EXCLUDED.driver_name,
			driver_phone = EXCLUDED.driver_phone, helper_driver_code = EXCLUDED.helper_driver_code,
			helper_driver_name = EXCLUDED.helper_driver_name, updated_by = EXCLUDED.updated_by, updated_at = statement_timestamp()`,
		b.Code, b.BookingRequestCode, b.VendorCode, in.VehicleCode, in.VehicleNumber, in.DriverCode, in.DriverName, in.DriverPhone, helper, actor, typedVehicle)
	if err != nil {
		return fmt.Errorf("save vehicle details: %w", err)
	}
	return nil
}

func (r *Repository) setRanks(ctx context.Context, ranks map[string]*int) error {
	tx, err := database.Transaction(ctx)
	if err != nil {
		return err
	}
	for code, rank := range ranks {
		if _, err := tx.Exec(ctx, "UPDATE booking_bids SET rank = $2 WHERE code = $1 AND rank IS DISTINCT FROM $2", code, rank); err != nil {
			return fmt.Errorf("update bid rank: %w", err)
		}
	}
	return nil
}

const bidViewSelect = `SELECT b.code, b.booking_request_code, b.vendor_code, c.name, status_name(b.status_code), b.rate, b.rank,
	b.response_count, b.is_approved, b.approved_by, b.approved_at, b.responded_at, b.expiry_in_min, b.expiry_datetime, b.priority,
	b.vehicle_code, COALESCE(vd.vehicle_number, v.registration_number), b.driver_code, COALESCE(vd.driver_name, d.full_name),
	COALESCE(vd.driver_phone, d.phone), b.helper_driver_code, COALESCE(vd.helper_driver_name, hd.full_name), b.version,
	b.expiry_reason_code, (SELECT name FROM bid_expiry_reasons er WHERE er.code = b.expiry_reason_code)
	FROM booking_bids b
	LEFT JOIN booking_vehicle_details vd ON vd.booking_bid_code = b.code
	LEFT JOIN booking_requests r ON r.code = b.booking_request_code
	LEFT JOIN carriers c ON c.code = b.vendor_code
	LEFT JOIN vehicles v ON v.code = b.vehicle_code
	LEFT JOIN users d ON d.code = b.driver_code
	LEFT JOIN users hd ON hd.code = b.helper_driver_code`

func scanBidView(row pgx.Row) (Bid, error) {
	var b Bid
	err := row.Scan(&b.Code, &b.BookingRequestCode, &b.VendorCode, &b.VendorName, &b.StatusCode, &b.Rate, &b.Rank,
		&b.ResponseCount, &b.IsApproved, &b.ApprovedBy, &b.ApprovedAt, &b.RespondedAt, &b.ExpiryInMin, &b.ExpiryDatetime, &b.Priority,
		&b.VehicleCode, &b.VehicleNumber, &b.DriverCode, &b.DriverName, &b.DriverPhone, &b.HelperDriverCode, &b.HelperDriverName, &b.Version,
		&b.ExpiryReasonCode, &b.ExpiryReasonName)
	if err != nil {
		return Bid{}, fmt.Errorf("scan booking bid view: %w", err)
	}
	utc(b.ApprovedAt, b.RespondedAt, b.ExpiryDatetime)
	return b, nil
}

func (r *Repository) bidView(ctx context.Context, code string, dispatcher *string) (Bid, error) {
	return scanBidView(r.db(ctx).QueryRow(ctx, bidViewSelect+" WHERE b.code = $1 AND "+
		dispatcherOriginScope("r.origin_branch_code", "$2"), code, dispatcher))
}

// bidViews lists bids of one request (dispatcher) or of one vendor (vendor inbox).
func (r *Repository) bidViews(ctx context.Context, requestCode, vendorCode, status string, dispatcher *string) ([]Bid, error) {
	where, args := []string{dispatcherOriginScope("r.origin_branch_code", "$1")}, []any{dispatcher}
	add := func(cond string, v any) { args = append(args, v); where = append(where, fmt.Sprintf(cond, len(args))) }
	if requestCode != "" {
		add("b.booking_request_code = $%d", requestCode)
	}
	if vendorCode != "" {
		add("b.vendor_code = $%d", vendorCode)
	}
	if status != "" {
		add("b.status_code = status_code_of($%d)", status)
	}
	order := " ORDER BY b.rank NULLS LAST, b.responded_at NULLS LAST, b.code"
	if requestCode == "" {
		order = " ORDER BY b.created_at DESC, b.code DESC"
	}
	rows, err := r.db(ctx).Query(ctx, bidViewSelect+" WHERE "+strings.Join(where, " AND ")+order, args...)
	if err != nil {
		return nil, fmt.Errorf("query booking bids: %w", err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Bid, error) { return scanBidView(row) })
}

// ---- responses ----

func (r *Repository) insertResponse(ctx context.Context, bidCode string, sequence int, rate money.Rate, actor string) error {
	tx, err := database.Transaction(ctx)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO booking_bid_responses (booking_bid_code, sequence, rate, created_by, updated_by, created_at, updated_at)
		VALUES ($1, $2, $3, NULLIF($4, ''), NULLIF($4, ''), statement_timestamp(), statement_timestamp())`, bidCode, sequence, rate, actor)
	if err != nil {
		return fmt.Errorf("insert bid response: %w", err)
	}
	return nil
}

func (r *Repository) setLatestResponseRank(ctx context.Context, bidCode string, rank *int) error {
	tx, err := database.Transaction(ctx)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE booking_bid_responses SET rank = $2 WHERE booking_bid_code = $1
		AND sequence = (SELECT max(sequence) FROM booking_bid_responses WHERE booking_bid_code = $1)`, bidCode, rank)
	if err != nil {
		return fmt.Errorf("update response rank: %w", err)
	}
	return nil
}

func (r *Repository) responses(ctx context.Context, bidCode string) ([]BidResponse, error) {
	rows, err := r.db(ctx).Query(ctx, `SELECT sequence, rate, rank, created_at FROM booking_bid_responses
		WHERE booking_bid_code = $1 ORDER BY sequence`, bidCode)
	if err != nil {
		return nil, fmt.Errorf("query bid responses: %w", err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (BidResponse, error) {
		var x BidResponse
		err := row.Scan(&x.Sequence, &x.Rate, &x.Rank, &x.CreatedAt)
		x.CreatedAt = x.CreatedAt.UTC()
		return x, err
	})
}

// ---- history ----

func (r *Repository) addHistory(ctx context.Context, requestCode string, bidCode *string, status, text, remarks, actor string) error {
	tx, err := database.Transaction(ctx)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO booking_histories (booking_request_code, booking_bid_code, status_code, description, remarks,
			created_by, updated_by, created_at, updated_at)
		VALUES ($1, $2, status_code_of($3), $4, NULLIF($5, ''), NULLIF($6, ''), NULLIF($6, ''), clock_timestamp(), clock_timestamp())`,
		requestCode, bidCode, status, text, remarks, actor)
	if err != nil {
		return fmt.Errorf("insert booking history: %w", err)
	}
	return nil
}

func (r *Repository) history(ctx context.Context, requestCode string) ([]HistoryItem, error) {
	rows, err := r.db(ctx).Query(ctx, `SELECT booking_request_code, booking_bid_code, status_name(status_code), description, remarks,
		created_by, created_at FROM booking_histories WHERE booking_request_code = $1 ORDER BY created_at DESC, code DESC`, requestCode)
	if err != nil {
		return nil, fmt.Errorf("query booking history: %w", err)
	}
	history, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (HistoryItem, error) {
		var h HistoryItem
		err := row.Scan(&h.BookingRequestCode, &h.BookingBidCode, &h.StatusCode, &h.Text, &h.Remarks, &h.Actor, &h.At)
		h.At = h.At.UTC()
		return h, err
	})
	if err != nil {
		return nil, err
	}
	addCreationRecipients(history)
	return history, nil
}

// ---- lookups ----

func (r *Repository) customers(ctx context.Context) ([]Customer, error) {
	rows, err := r.db(ctx).Query(ctx, `SELECT code, full_name FROM users WHERE role = 'customer' AND is_active ORDER BY full_name, code`)
	if err != nil {
		return nil, fmt.Errorf("query customers: %w", err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Customer, error) {
		var c Customer
		return c, row.Scan(&c.Code, &c.Name)
	})
}

func (r *Repository) activeCustomer(ctx context.Context, code string) (bool, error) {
	var ok bool
	err := r.db(ctx).QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM users WHERE code = $1 AND role = 'customer' AND is_active)", code).Scan(&ok)
	return ok, err
}

func (r *Repository) carrierName(ctx context.Context, code string) string {
	var name *string
	_ = r.db(ctx).QueryRow(ctx, "SELECT name FROM carriers WHERE code = $1", code).Scan(&name)
	if name == nil {
		return code
	}
	return *name
}

// nextDueRequest claims one open request whose bidding deadline passed, skipping rows someone else holds.
func (r *Repository) nextDueRequest(ctx context.Context, exclude []string, dispatcher *string) (request, bool, error) {
	q, err := scanRequest(r.db(ctx).QueryRow(ctx, "SELECT "+requestColumns+` FROM booking_requests
		WHERE `+statusIn("status_code", "BOOKING_REQUEST", BRPendingBID, BRPendingApproval)+` AND expiry_datetime <= statement_timestamp()
		AND (status_code = status_code_of('BR_PENDING_BID') OR approval_mode IN ('AUTO_LOWEST_RATE', 'AUTO_FIRST_ACCEPT')
			OR EXISTS (SELECT 1 FROM booking_bids b WHERE b.booking_request_code = booking_requests.code AND b.status_code = status_code_of('BB_PENDING')))
		AND NOT (code = ANY(COALESCE($1::text[], ARRAY[]::text[]))) AND `+dispatcherOriginScope("booking_requests.origin_branch_code", "$2")+
		" ORDER BY expiry_datetime, code LIMIT 1 FOR UPDATE SKIP LOCKED", exclude, dispatcher))
	if err != nil {
		if isNoRows(err) {
			return request{}, false, nil
		}
		return request{}, false, err
	}
	return q, true, nil
}

// nextRequestWithDueBid claims one open request that has a pending bid past its own expiry, skipping rows
// someone else holds. This is how a single priority group times out before the whole request does.
func (r *Repository) nextRequestWithDueBid(ctx context.Context, exclude []string, dispatcher *string) (request, bool, error) {
	q, err := scanRequest(r.db(ctx).QueryRow(ctx, "SELECT "+requestColumns+` FROM booking_requests
		WHERE `+statusIn("status_code", "BOOKING_REQUEST", BRPendingBID, BRPendingApproval)+`
		AND EXISTS (SELECT 1 FROM booking_bids b WHERE b.booking_request_code = booking_requests.code
			AND b.status_code = status_code_of('BB_PENDING') AND b.expiry_datetime <= statement_timestamp())
		AND NOT (code = ANY(COALESCE($1::text[], ARRAY[]::text[]))) AND `+dispatcherOriginScope("booking_requests.origin_branch_code", "$2")+
		" ORDER BY code LIMIT 1 FOR UPDATE SKIP LOCKED", exclude, dispatcher))
	if err != nil {
		if isNoRows(err) {
			return request{}, false, nil
		}
		return request{}, false, err
	}
	return q, true, nil
}

// ---- idempotency ----

type storedResponse struct {
	Hash   string
	Status int
	Body   json.RawMessage
}

func (r *Repository) claimIdempotencyKey(ctx context.Context, userCode, actor, key, hash string) (bool, error) {
	tx, err := database.Transaction(ctx)
	if err != nil {
		return false, err
	}
	// The unique index makes a competing insert wait for the first transaction to finish.
	tag, err := tx.Exec(ctx, `INSERT INTO idempotency_keys (key, user_code, request_hash, created_by, updated_by)
		VALUES ($2, $1, $3, NULLIF($4, ''), NULLIF($4, ''))
		ON CONFLICT (user_code, key) DO NOTHING`, userCode, key, hash, actor)
	if err != nil {
		return false, fmt.Errorf("claim booking idempotency key: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

func (r *Repository) idempotent(ctx context.Context, userCode, key string) (storedResponse, error) {
	var s storedResponse
	err := r.db(ctx).QueryRow(ctx, `SELECT request_hash, response_status, response_body FROM idempotency_keys
		WHERE user_code = $1 AND key = $2`, userCode, key).Scan(&s.Hash, &s.Status, &s.Body)
	if err != nil {
		return storedResponse{}, fmt.Errorf("read booking idempotency response: %w", err)
	}
	return s, nil
}

func (r *Repository) completeIdempotencyKey(ctx context.Context, userCode, key string, result storedResponse) (json.RawMessage, error) {
	var body json.RawMessage
	err := r.db(ctx).QueryRow(ctx, `UPDATE idempotency_keys
		SET response_status = $3, response_body = $4, updated_at = statement_timestamp()
		WHERE user_code = $1 AND key = $2 RETURNING response_body`, userCode, key, result.Status, result.Body).Scan(&body)
	if err != nil {
		return nil, fmt.Errorf("store booking idempotency response: %w", err)
	}
	return body, nil
}

// ---- helpers ----

func utc(ts ...*time.Time) {
	for _, t := range ts {
		if t != nil {
			*t = t.UTC()
		}
	}
}

func nullJSON(raw json.RawMessage) any {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	return []byte(raw)
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// likeEscape makes % and _ in user text match themselves in a LIKE pattern.
func likeEscape(s string) string {
	return strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(s)
}
