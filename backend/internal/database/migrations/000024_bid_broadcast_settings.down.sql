BEGIN;

ALTER TABLE booking_requests DROP COLUMN bid_broadcast_mode;
ALTER TABLE bid_allocation_criteria DROP COLUMN tier_wait_minutes, DROP COLUMN broadcast_mode;

COMMIT;
