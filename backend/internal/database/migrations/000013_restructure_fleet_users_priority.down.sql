BEGIN;

DROP TABLE IF EXISTS bid_allocation_criteria, bid_priorities;
DROP SEQUENCE IF EXISTS bid_allocation_criteria_code_seq, bid_priorities_code_seq;

DROP INDEX IF EXISTS booking_bids_request_priority_idx, booking_bids_expiry_idx;
ALTER TABLE booking_bids DROP COLUMN priority, DROP COLUMN expiry_datetime, DROP COLUMN expiry_in_min;
ALTER TABLE booking_requests DROP COLUMN current_priority, DROP COLUMN expiry_in_min;
ALTER INDEX booking_requests_expiry_idx RENAME TO booking_requests_deadline_idx;
ALTER TABLE booking_requests RENAME COLUMN expiry_datetime TO bid_expires_at;

ALTER TABLE vehicles DROP COLUMN trailer_numbers, DROP COLUMN capacity, DROP COLUMN breadth, DROP COLUMN length;

DROP INDEX IF EXISTS carriers_branch_codes_idx, carriers_vehicle_type_codes_idx;
ALTER TABLE carriers DROP COLUMN branch_codes, DROP COLUMN vehicle_type_codes, DROP COLUMN backup_email;

ALTER TABLE users ADD COLUMN city_code TEXT;
CREATE INDEX users_city_code_idx ON users (city_code);
DROP INDEX IF EXISTS users_user_type_idx, users_branch_code_idx;
ALTER TABLE users DROP CONSTRAINT users_user_type_valid;
-- phone and license_number belong to 000012; its down migration removes them.
ALTER TABLE users DROP COLUMN branch_code, DROP COLUMN user_type;

COMMIT;
