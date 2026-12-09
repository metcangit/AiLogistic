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

-- Field executives go back to an empty drivers table; their user rows stay.
CREATE SEQUENCE drivers_code_seq;
CREATE TABLE drivers (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code TEXT NOT NULL UNIQUE DEFAULT next_prefixed_code('DRV', 'drivers_code_seq'),
    name TEXT,
    phone TEXT,
    license_number TEXT,
    carrier_code TEXT,
    is_active BOOLEAN DEFAULT true,
    created_by TEXT,
    updated_by TEXT,
    created_at TIMESTAMPTZ DEFAULT now(),
    updated_at TIMESTAMPTZ DEFAULT now(),
    CONSTRAINT drivers_code_format CHECK (code ~ '^DRV-[0-9]{6,}$')
);
CREATE INDEX drivers_carrier_idx ON drivers (carrier_code);
CREATE TRIGGER drivers_code_immutable BEFORE UPDATE ON drivers FOR EACH ROW EXECUTE FUNCTION reject_code_change();

ALTER TABLE users ADD COLUMN city_code TEXT;
CREATE INDEX users_city_code_idx ON users (city_code);
DROP INDEX IF EXISTS users_user_type_idx, users_branch_code_idx;
ALTER TABLE users DROP CONSTRAINT users_user_type_valid;
ALTER TABLE users DROP COLUMN license_number, DROP COLUMN phone, DROP COLUMN branch_code, DROP COLUMN user_type;

COMMIT;
