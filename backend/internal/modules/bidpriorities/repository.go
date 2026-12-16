package bidpriorities

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"logistics/internal/database"
)

const (
	priorityColumns = "id::text, code, origin_branch_code, destination_branch_code, vehicle_type_code, carrier_code, priority, is_active, created_by, updated_by, created_at, updated_at"
	criteriaColumns = "id::text, code, criteria_type, name, description, sequence, is_active, created_by, updated_by, created_at, updated_at"

	carrierActive    = `c.is_active IS TRUE`
	allowsType       = `(cardinality(COALESCE(c.vehicle_type_codes, '{}')) = 0 OR %s = ANY(c.vehicle_type_codes)) IS TRUE`
	servesOrigin     = `(cardinality(COALESCE(c.branch_codes, '{}')) = 0 OR %s = ANY(c.branch_codes)) IS TRUE`
	hasActiveVehicle = `EXISTS (SELECT 1 FROM vehicles v WHERE v.carrier_code = c.code AND v.vehicle_type_code = %s AND v.is_active IS TRUE)`
)

// The same eligibility rules apply to both priority writes and offer allocation.
func eligibleCarrier(vehicleType, origin string) string {
	return carrierActive + " AND " + fmt.Sprintf(allowsType, vehicleType) + " AND " +
		fmt.Sprintf(servesOrigin, origin) + " AND " + fmt.Sprintf(hasActiveVehicle, vehicleType)
}

type Repository struct{ pool *pgxpool.Pool }

func NewRepository(pool *pgxpool.Pool) *Repository { return &Repository{pool: pool} }

type dbtx interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
}

// db joins the caller's transaction when there is one, so the booking flow reads under its own locks.
func (r *Repository) db(ctx context.Context) dbtx {
	if tx, err := database.Transaction(ctx); err == nil {
		return tx
	}
	return r.pool
}

func (r *Repository) listPriorities(ctx context.Context, f PriorityFilter) ([]BidPriority, error) {
	rows, err := r.db(ctx).Query(ctx, "SELECT "+priorityColumns+` FROM bid_priorities
		WHERE ($1 = '' OR origin_branch_code = $1) AND ($2 = '' OR destination_branch_code = $2)
		AND ($3 = '' OR vehicle_type_code = $3) AND ($4 = '' OR carrier_code = $4)
		ORDER BY origin_branch_code, destination_branch_code, vehicle_type_code, priority, carrier_code`,
		f.OriginBranchCode, f.DestinationBranchCode, f.VehicleTypeCode, f.CarrierCode)
	if err != nil {
		return nil, fmt.Errorf("query bid priorities: %w", err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (BidPriority, error) { return scanPriority(row) })
}

func (r *Repository) getPriority(ctx context.Context, code string) (BidPriority, error) {
	return scanPriority(r.db(ctx).QueryRow(ctx, "SELECT "+priorityColumns+" FROM bid_priorities WHERE code = $1", code))
}

func (r *Repository) insertPriority(ctx context.Context, p BidPriority) (BidPriority, error) {
	return scanPriority(r.db(ctx).QueryRow(ctx, `
		INSERT INTO bid_priorities (origin_branch_code, destination_branch_code, vehicle_type_code, carrier_code, priority, is_active,
			created_by, updated_by, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10) RETURNING `+priorityColumns,
		p.OriginBranchCode, p.DestinationBranchCode, p.VehicleTypeCode, p.CarrierCode, p.Priority, p.IsActive,
		p.CreatedBy, p.UpdatedBy, p.CreatedAt, p.UpdatedAt))
}

func (r *Repository) updatePriority(ctx context.Context, code string, u PriorityUpdate, actor string) (BidPriority, error) {
	return scanPriority(r.db(ctx).QueryRow(ctx, `
		UPDATE bid_priorities SET priority = COALESCE($2, priority), is_active = COALESCE($3, is_active),
			updated_by = NULLIF($4, ''), updated_at = statement_timestamp()
		WHERE code = $1 RETURNING `+priorityColumns, code, u.Priority, u.IsActive, actor))
}

func (r *Repository) listCriteria(ctx context.Context) ([]Criteria, error) {
	rows, err := r.db(ctx).Query(ctx, "SELECT "+criteriaColumns+" FROM bid_allocation_criteria ORDER BY sequence, code")
	if err != nil {
		return nil, fmt.Errorf("query allocation criteria: %w", err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Criteria, error) { return scanCriteria(row) })
}

func (r *Repository) updateCriteria(ctx context.Context, code string, u CriteriaUpdate, actor string) (Criteria, error) {
	// Keep both legacy codes in sync in one statement, even for older clients.
	// Sequence changes still belong only to the requested row.
	return scanCriteria(r.db(ctx).QueryRow(ctx, `
		WITH updated AS (
			UPDATE bid_allocation_criteria SET
				sequence = CASE WHEN code = $1 THEN COALESCE($2, sequence) ELSE sequence END,
				is_active = COALESCE($3, is_active),
				updated_by = NULLIF($4, ''), updated_at = statement_timestamp()
			WHERE code = $1 OR ($3::boolean IS NOT NULL
				AND criteria_type IN ('LANE_MATCH', 'PRIORITY_ORDER')
				AND EXISTS (SELECT 1 FROM bid_allocation_criteria
					WHERE code = $1 AND criteria_type IN ('LANE_MATCH', 'PRIORITY_ORDER')))
			RETURNING *
		)
		SELECT `+criteriaColumns+` FROM updated WHERE code = $1`, code, u.Sequence, u.IsActive, actor))
}

// activeCriteria returns enabled criteria in evaluation order.
func (r *Repository) activeCriteria(ctx context.Context) ([]string, error) {
	rows, err := r.db(ctx).Query(ctx, `SELECT criteria_type FROM bid_allocation_criteria
		WHERE criteria_type IS NOT NULL AND is_active IS NOT FALSE
		ORDER BY sequence NULLS LAST, code`)
	if err != nil {
		return nil, fmt.Errorf("read allocation criteria: %w", err)
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

func (r *Repository) broadcastSettings(ctx context.Context) (BroadcastSettings, error) {
	settings := BroadcastSettings{Mode: BroadcastByTier}
	err := r.db(ctx).QueryRow(ctx, `
		SELECT COALESCE(broadcast_mode, 'TIER_BY_TIER'), tier_wait_minutes
		FROM bid_allocation_criteria WHERE criteria_type = 'PRIORITY_ORDER'`).
		Scan(&settings.Mode, &settings.TierWaitMinutes)
	if err == pgx.ErrNoRows {
		return settings, nil
	}
	return settings, wrap("read bid broadcast settings", err)
}

func (r *Repository) updateBroadcastSettings(ctx context.Context, in BroadcastSettings, actor string) (BroadcastSettings, error) {
	var saved BroadcastSettings
	err := r.db(ctx).QueryRow(ctx, `
		UPDATE bid_allocation_criteria SET broadcast_mode = $1, tier_wait_minutes = $2,
			updated_by = NULLIF($3, ''), updated_at = statement_timestamp()
		WHERE criteria_type = 'PRIORITY_ORDER'
		RETURNING broadcast_mode, tier_wait_minutes`, in.Mode, in.TierWaitMinutes, actor).
		Scan(&saved.Mode, &saved.TierWaitMinutes)
	return saved, wrap("update bid broadcast settings", err)
}

func (r *Repository) getCriteria(ctx context.Context, code string) (Criteria, error) {
	return scanCriteria(r.db(ctx).QueryRow(ctx, "SELECT "+criteriaColumns+" FROM bid_allocation_criteria WHERE code = $1", code))
}

func (r *Repository) insertCriteria(ctx context.Context, criteriaType, name, description, actor string) (Criteria, error) {
	return scanCriteria(r.db(ctx).QueryRow(ctx, `
		INSERT INTO bid_allocation_criteria (criteria_type, name, description, sequence, created_by, updated_by)
		VALUES ($1, $2, $3, (SELECT COALESCE(max(sequence), 0) + 1 FROM bid_allocation_criteria), NULLIF($4, ''), NULLIF($4, ''))
		RETURNING `+criteriaColumns, criteriaType, name, description, actor))
}

func (r *Repository) deleteCriteria(ctx context.Context, code string) error {
	var deleted string
	err := r.db(ctx).QueryRow(ctx, "DELETE FROM bid_allocation_criteria WHERE code = $1 RETURNING code", code).Scan(&deleted)
	return wrap("delete allocation criteria", err)
}

// freeVehicles is, per carrier, the vehicles of the type it said are free on the pickup day (Vehicle capacity)
// less its offers already approved or confirmed for that day. The day is in the origin branch's timezone.
type freeVehicleCount struct {
	count         map[string]int
	typeName, day string
}

func (r *Repository) freeVehicles(ctx context.Context, carriers []string, vehicleType, origin string, pickup time.Time) (freeVehicleCount, error) {
	out := freeVehicleCount{count: map[string]int{}}
	rows, err := r.db(ctx).Query(ctx, `
		WITH d AS (
			SELECT ($4::timestamptz AT TIME ZONE COALESCE(NULLIF((SELECT timezone FROM branches WHERE code = $3), ''), 'Asia/Kolkata'))::date AS day
		)
		SELECT c.code,
			COALESCE((SELECT sum(vc.count) FROM vehicle_capacities vc
				WHERE vc.carrier_code = c.code AND vc.vehicle_type_code = $2 AND d.day BETWEEN vc.from_date AND vc.to_date), 0)
			- (SELECT count(*) FROM booking_bids bb
				JOIN booking_requests br ON br.code = bb.booking_request_code
				LEFT JOIN branches ob ON ob.code = br.origin_branch_code
				WHERE bb.vendor_code = c.code AND br.vehicle_type_code = $2
				AND status_name(bb.status_code) IN ('BB_APPROVED', 'BB_CONFIRMED')
				AND (br.appointment_time AT TIME ZONE COALESCE(NULLIF(ob.timezone, ''), 'Asia/Kolkata'))::date = d.day),
			COALESCE((SELECT name FROM vehicle_types WHERE code = $2), $2),
			to_char(d.day, 'FMDD Mon')
		FROM carriers c, d WHERE c.code = ANY($1::text[])`,
		nonNil(carriers), vehicleType, origin, pickup)
	if err != nil {
		return out, fmt.Errorf("free vehicles: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var code string
		var n int
		if err := rows.Scan(&code, &n, &out.typeName, &out.day); err != nil {
			return out, fmt.Errorf("free vehicles: %w", err)
		}
		out.count[code] = n
	}
	if out.day == "" {
		var tn, day string
		_ = r.db(ctx).QueryRow(ctx, `SELECT COALESCE((SELECT name FROM vehicle_types WHERE code = $1), $1), to_char($2::timestamptz AT TIME ZONE 'Asia/Kolkata', 'FMDD Mon')`,
			vehicleType, pickup).Scan(&tn, &day)
		out.typeName, out.day = tn, day
	}
	return out, rows.Err()
}

// carrierScores is what the ordering criteria compare, for each carrier:
// distance from its base (the home branch of its vendor accounts) to the pickup branch, its offers on
// this lane in the last 30 days, and how many of its answered offers in the last 90 days it accepted.
func (r *Repository) carrierScores(ctx context.Context, carriers []string, q Query) (map[string]carrierScore, error) {
	rows, err := r.db(ctx).Query(ctx, `
		SELECT c.code,
			(SELECT min(6371 * 2 * asin(sqrt(
					power(sin(radians((hb.latitude - o.latitude)::float8) / 2), 2) +
					cos(radians(o.latitude::float8)) * cos(radians(hb.latitude::float8)) *
					power(sin(radians((hb.longitude - o.longitude)::float8) / 2), 2))))
				FROM users u JOIN branches hb ON hb.code = u.branch_code, branches o
				WHERE u.carrier_code = c.code AND u.role = 'vendor' AND u.is_active IS TRUE AND o.code = $2
				AND hb.latitude IS NOT NULL AND o.latitude IS NOT NULL),
			(SELECT count(*) FROM booking_bids bb JOIN booking_requests br ON br.code = bb.booking_request_code
				WHERE bb.vendor_code = c.code AND br.origin_branch_code = $2 AND br.destination_branch_code = $3
				AND br.vehicle_type_code = $4 AND bb.created_at > now() - interval '30 days'),
			(SELECT max(bb.created_at) FROM booking_bids bb JOIN booking_requests br ON br.code = bb.booking_request_code
				WHERE bb.vendor_code = c.code AND br.origin_branch_code = $2 AND br.destination_branch_code = $3 AND br.vehicle_type_code = $4),
			(SELECT count(*) FROM booking_bids bb WHERE bb.vendor_code = c.code AND bb.created_at > now() - interval '90 days'
				AND EXISTS (SELECT 1 FROM booking_histories h WHERE h.booking_bid_code = bb.code AND status_name(h.status_code) = 'BB_ACCEPTED')),
			(SELECT count(*) FROM booking_bids bb WHERE bb.vendor_code = c.code AND bb.created_at > now() - interval '90 days'
				AND status_name(bb.status_code) <> 'BB_PENDING')
		FROM carriers c WHERE c.code = ANY($1::text[])`,
		nonNil(carriers), q.OriginBranchCode, q.DestinationBranchCode, q.VehicleTypeCode)
	if err != nil {
		return nil, fmt.Errorf("carrier scores: %w", err)
	}
	defer rows.Close()
	out := map[string]carrierScore{}
	for rows.Next() {
		var code string
		var sc carrierScore
		var last *time.Time
		if err := rows.Scan(&code, &sc.distanceKm, &sc.recentOffers, &last, &sc.accepted, &sc.finishedOffers); err != nil {
			return nil, fmt.Errorf("carrier scores: %w", err)
		}
		if last != nil {
			sc.lastOffer = *last
		}
		if sc.accepted > sc.finishedOffers {
			sc.accepted = sc.finishedOffers
		}
		out[code] = sc
	}
	return out, rows.Err()
}

// laneRows counts the active priority rows set up for the lane, whoever the carrier.
func (r *Repository) laneRows(ctx context.Context, q Query) (int, error) {
	var n int
	err := r.db(ctx).QueryRow(ctx, `SELECT count(*) FROM bid_priorities WHERE is_active IS TRUE
		AND origin_branch_code = $1 AND destination_branch_code = $2 AND vehicle_type_code = $3`,
		q.OriginBranchCode, q.DestinationBranchCode, q.VehicleTypeCode).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("count lane priorities: %w", err)
	}
	return n, nil
}

// nextLaneGroup returns the lowest priority above AfterPriority on the lane and its eligible carriers.
func (r *Repository) nextLaneGroup(ctx context.Context, q Query) (Group, bool, error) {
	var g Group
	err := r.db(ctx).QueryRow(ctx, `
		SELECT bp.priority, array_agg(bp.carrier_code ORDER BY bp.carrier_code)
		FROM bid_priorities bp JOIN carriers c ON c.code = bp.carrier_code
		WHERE bp.is_active IS TRUE AND bp.origin_branch_code = $1 AND bp.destination_branch_code = $2 AND bp.vehicle_type_code = $3
		AND bp.priority > $4 AND NOT (bp.carrier_code = ANY($5::text[])) AND `+eligibleCarrier("$3", "$1")+`
		GROUP BY bp.priority ORDER BY bp.priority LIMIT 1`,
		q.OriginBranchCode, q.DestinationBranchCode, q.VehicleTypeCode, q.AfterPriority, nonNil(q.ExcludeCarriers)).Scan(&g.Priority, &g.CarrierCodes)
	if err == pgx.ErrNoRows {
		return Group{}, false, nil
	}
	if err != nil {
		return Group{}, false, fmt.Errorf("next lane group: %w", err)
	}
	return g, true, nil
}

// allLaneCarriers is every eligible carrier on the lane (used for simultaneous broadcast).
func (r *Repository) allLaneCarriers(ctx context.Context, q Query) ([]string, error) {
	return r.carriers(ctx, `SELECT DISTINCT bp.carrier_code FROM bid_priorities bp JOIN carriers c ON c.code = bp.carrier_code
		WHERE bp.is_active IS TRUE AND bp.origin_branch_code = $1 AND bp.destination_branch_code = $2 AND bp.vehicle_type_code = $3
		AND NOT (bp.carrier_code = ANY($4::text[])) AND `+eligibleCarrier("$3", "$1")+` ORDER BY 1`,
		q.OriginBranchCode, q.DestinationBranchCode, q.VehicleTypeCode, nonNil(q.ExcludeCarriers))
}

// eligibleCarriers is every carrier that can serve the request (eligibleCarrier), when the lane has no priorities.
func (r *Repository) eligibleCarriers(ctx context.Context, q Query) ([]string, error) {
	return r.carriers(ctx, `SELECT c.code FROM carriers c WHERE NOT (c.code = ANY($2::text[])) AND `+eligibleCarrier("$1", "$3")+` ORDER BY c.name, c.code`,
		q.VehicleTypeCode, nonNil(q.ExcludeCarriers), q.OriginBranchCode)
}

func (r *Repository) carriers(ctx context.Context, sql string, args ...any) ([]string, error) {
	rows, err := r.db(ctx).Query(ctx, sql, args...)
	if err != nil {
		return nil, fmt.Errorf("query carriers: %w", err)
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// ---- reference checks for writes ----

type carrierEligibility struct {
	active, allowsType, servesOrigin, hasActiveVehicle bool
}

func (r *Repository) carrierEligibility(ctx context.Context, carrier, vehicleType, origin string) (carrierEligibility, error) {
	var result carrierEligibility
	query := "SELECT " + carrierActive + ", " + fmt.Sprintf(allowsType, "$2") + ", " +
		fmt.Sprintf(servesOrigin, "$3") + ", " + fmt.Sprintf(hasActiveVehicle, "$2") + " FROM carriers c WHERE c.code = $1"
	err := r.db(ctx).QueryRow(ctx, query, carrier, vehicleType, origin).
		Scan(&result.active, &result.allowsType, &result.servesOrigin, &result.hasActiveVehicle)
	if err == pgx.ErrNoRows {
		return result, nil
	}
	return result, wrap("check priority carrier eligibility", err)
}

func (r *Repository) activeCount(ctx context.Context, table string, code string) (bool, error) {
	var ok bool
	err := r.db(ctx).QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM "+table+" WHERE code = $1 AND is_active IS TRUE)", code).Scan(&ok)
	if err != nil {
		return false, fmt.Errorf("check %s: %w", table, err)
	}
	return ok, nil
}

func scanPriority(row pgx.Row) (BidPriority, error) {
	var p BidPriority
	err := row.Scan(&p.ID, &p.Code, &p.OriginBranchCode, &p.DestinationBranchCode, &p.VehicleTypeCode, &p.CarrierCode, &p.Priority,
		&p.IsActive, &p.CreatedBy, &p.UpdatedBy, &p.CreatedAt, &p.UpdatedAt)
	p.CreatedAt, p.UpdatedAt = p.CreatedAt.UTC(), p.UpdatedAt.UTC()
	return p, wrap("scan bid priority", err)
}

func scanCriteria(row pgx.Row) (Criteria, error) {
	var c Criteria
	err := row.Scan(&c.ID, &c.Code, &c.CriteriaType, &c.Name, &c.Description, &c.Sequence, &c.IsActive, &c.CreatedBy, &c.UpdatedBy, &c.CreatedAt, &c.UpdatedAt)
	c.CreatedAt, c.UpdatedAt = c.CreatedAt.UTC(), c.UpdatedAt.UTC()
	return c, wrap("scan allocation criteria", err)
}

func nonNil(v []string) []string {
	if v == nil {
		return []string{}
	}
	return v
}

func wrap(op string, err error) error {
	if err != nil {
		return fmt.Errorf("%s: %w", op, err)
	}
	return nil
}
