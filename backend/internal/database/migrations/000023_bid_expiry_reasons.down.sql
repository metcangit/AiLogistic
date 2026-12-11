BEGIN;

ALTER TABLE booking_bids DROP COLUMN IF EXISTS expiry_reason_code;
ALTER TABLE booking_requests DROP COLUMN IF EXISTS expiry_reason_code;
DROP TABLE IF EXISTS bid_expiry_reasons;

COMMIT;
