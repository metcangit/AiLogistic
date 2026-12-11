BEGIN;

ALTER TABLE bid_allocation_criteria
    ADD COLUMN broadcast_mode TEXT CHECK (broadcast_mode IN ('ALL_AT_ONCE', 'TIER_BY_TIER')),
    ADD COLUMN tier_wait_minutes INTEGER CHECK (tier_wait_minutes BETWEEN 1 AND 10080);

UPDATE bid_allocation_criteria
SET broadcast_mode = CASE WHEN is_active IS FALSE THEN 'ALL_AT_ONCE' ELSE 'TIER_BY_TIER' END,
    is_active = true, updated_by = 'system', updated_at = now()
WHERE criteria_type = 'PRIORITY_ORDER';

UPDATE bid_allocation_criteria SET is_active = true, updated_by = 'system', updated_at = now()
WHERE criteria_type = 'LANE_MATCH' AND is_active IS FALSE;

ALTER TABLE booking_requests
    ADD COLUMN bid_broadcast_mode TEXT CHECK (bid_broadcast_mode IN ('ALL_AT_ONCE', 'TIER_BY_TIER'));

UPDATE booking_requests
SET bid_broadcast_mode = (
    SELECT broadcast_mode FROM bid_allocation_criteria WHERE criteria_type = 'PRIORITY_ORDER'
)
WHERE current_priority IS NOT NULL;

COMMIT;
