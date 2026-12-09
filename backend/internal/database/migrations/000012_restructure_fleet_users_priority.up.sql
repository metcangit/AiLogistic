BEGIN;

-- ---- users: user_type, home branch instead of city, phone/licence for field executives ----
ALTER TABLE users
    ADD COLUMN user_type TEXT,
    ADD COLUMN branch_code TEXT,
    ADD COLUMN phone TEXT,
    ADD COLUMN license_number TEXT;

UPDATE users SET user_type = CASE role
    WHEN 'driver' THEN 'FIELD_EXECUTIVE'
    WHEN 'vendor' THEN 'VENDOR'
    WHEN 'customer' THEN 'CUSTOMER'
    ELSE 'OFFICE_STAFF' END;

-- The home branch is the user's default row in user_branches (user_branches still holds all of them).
UPDATE users u SET branch_code = ub.branch_code
FROM user_branches ub WHERE ub.user_code = u.code AND ub.is_default;

ALTER TABLE users
    ADD CONSTRAINT users_user_type_valid CHECK (user_type IS NULL OR user_type IN ('OFFICE_STAFF', 'FIELD_EXECUTIVE', 'VENDOR', 'CUSTOMER'));
CREATE INDEX users_branch_code_idx ON users (branch_code);
CREATE INDEX users_user_type_idx ON users (user_type);

DROP INDEX IF EXISTS users_city_code_idx;
ALTER TABLE users DROP COLUMN city_code;

-- ---- drivers become field executives (users with user_type FIELD_EXECUTIVE) ----
CREATE TEMP TABLE driver_map (old_code TEXT PRIMARY KEY, new_code TEXT NOT NULL) ON COMMIT DROP;
DO $$
DECLARE
    d RECORD;
    created TEXT;
BEGIN
    FOR d IN SELECT * FROM drivers ORDER BY code LOOP
        -- No login yet: an unusable password hash and a reserved .invalid address until an admin sets real ones.
        INSERT INTO users (email, password_hash, full_name, role, username, is_active, user_type, carrier_code,
                           phone, license_number, created_by, updated_by)
        VALUES (lower(d.code) || '@field-executive.invalid', '!', COALESCE(d.name, d.code), 'driver', lower(d.code),
                COALESCE(d.is_active, true), 'FIELD_EXECUTIVE', d.carrier_code, d.phone, d.license_number, 'system', 'system')
        RETURNING code INTO created;
        INSERT INTO driver_map VALUES (d.code, created);
    END LOOP;
END;
$$;
UPDATE booking_bids b SET driver_code = m.new_code FROM driver_map m WHERE b.driver_code = m.old_code;
UPDATE booking_bids b SET helper_driver_code = m.new_code FROM driver_map m WHERE b.helper_driver_code = m.old_code;
DROP TABLE drivers;
DROP SEQUENCE drivers_code_seq;

-- ---- carriers: backup email, vehicle types and branches served ----
ALTER TABLE carriers
    ADD COLUMN backup_email TEXT,
    ADD COLUMN vehicle_type_codes TEXT[] DEFAULT '{}',
    ADD COLUMN branch_codes TEXT[] DEFAULT '{}';
UPDATE carriers c SET vehicle_type_codes = COALESCE(
    (SELECT array_agg(DISTINCT v.vehicle_type_code ORDER BY v.vehicle_type_code)
     FROM vehicles v WHERE v.carrier_code = c.code AND v.vehicle_type_code IS NOT NULL), '{}');
CREATE INDEX carriers_vehicle_type_codes_idx ON carriers USING GIN (vehicle_type_codes);
CREATE INDEX carriers_branch_codes_idx ON carriers USING GIN (branch_codes);

-- ---- vehicles: size (metres), capacity (tonnes) and trailers ----
ALTER TABLE vehicles
    ADD COLUMN length NUMERIC(8,2),
    ADD COLUMN breadth NUMERIC(8,2),
    ADD COLUMN capacity NUMERIC(10,2),
    ADD COLUMN trailer_numbers TEXT[] DEFAULT '{}',
    ADD CONSTRAINT vehicles_length_check CHECK (length IS NULL OR length > 0),
    ADD CONSTRAINT vehicles_breadth_check CHECK (breadth IS NULL OR breadth > 0),
    ADD CONSTRAINT vehicles_capacity_check CHECK (capacity IS NULL OR capacity > 0);
COMMENT ON COLUMN vehicles.length IS 'metres';
COMMENT ON COLUMN vehicles.breadth IS 'metres';
COMMENT ON COLUMN vehicles.capacity IS 'tonnes';

-- ---- booking requests and bids: expiry in minutes and the expiry time ----
ALTER TABLE booking_requests RENAME COLUMN bid_expires_at TO expiry_datetime;
ALTER INDEX booking_requests_deadline_idx RENAME TO booking_requests_expiry_idx;
ALTER TABLE booking_requests
    ADD COLUMN expiry_in_min INTEGER DEFAULT 60,
    ADD COLUMN current_priority INTEGER,
    ADD CONSTRAINT booking_requests_expiry_in_min_check CHECK (expiry_in_min IS NULL OR expiry_in_min > 0);
UPDATE booking_requests SET expiry_in_min = greatest(1, ceil(extract(epoch FROM (expiry_datetime - created_at)) / 60)::int)
WHERE expiry_datetime IS NOT NULL AND created_at IS NOT NULL;
UPDATE booking_requests SET current_priority = 1;

ALTER TABLE booking_bids
    ADD COLUMN expiry_in_min INTEGER DEFAULT 15,
    ADD COLUMN expiry_datetime TIMESTAMPTZ,
    ADD COLUMN priority INTEGER,
    ADD CONSTRAINT booking_bids_expiry_in_min_check CHECK (expiry_in_min IS NULL OR expiry_in_min > 0);
UPDATE booking_bids b SET expiry_datetime = r.expiry_datetime, priority = 1,
    expiry_in_min = greatest(1, ceil(extract(epoch FROM (r.expiry_datetime - b.created_at)) / 60)::int)
FROM booking_requests r WHERE r.code = b.booking_request_code AND r.expiry_datetime IS NOT NULL;
CREATE INDEX booking_bids_expiry_idx ON booking_bids (status_code, expiry_datetime);
CREATE INDEX booking_bids_request_priority_idx ON booking_bids (booking_request_code, priority);

-- ---- bid priorities and the allocation criteria configuration ----
CREATE SEQUENCE bid_priorities_code_seq;
CREATE TABLE bid_priorities (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code TEXT NOT NULL UNIQUE DEFAULT next_prefixed_code('BPR', 'bid_priorities_code_seq'),
    origin_branch_code TEXT,
    destination_branch_code TEXT,
    vehicle_type_code TEXT,
    carrier_code TEXT,
    priority INTEGER,
    is_active BOOLEAN DEFAULT true,
    created_by TEXT,
    updated_by TEXT,
    created_at TIMESTAMPTZ DEFAULT now(),
    updated_at TIMESTAMPTZ DEFAULT now(),
    CONSTRAINT bid_priorities_code_format CHECK (code ~ '^BPR-[0-9]{6,}$'),
    CONSTRAINT bid_priorities_priority_check CHECK (priority IS NULL OR priority >= 1)
);
-- One row per carrier on a lane; several carriers may share a priority.
CREATE UNIQUE INDEX bid_priorities_lane_carrier_key
    ON bid_priorities (origin_branch_code, destination_branch_code, vehicle_type_code, carrier_code);
CREATE INDEX bid_priorities_lane_idx
    ON bid_priorities (origin_branch_code, destination_branch_code, vehicle_type_code, priority);
CREATE TRIGGER bid_priorities_code_immutable BEFORE UPDATE ON bid_priorities FOR EACH ROW EXECUTE FUNCTION reject_code_change();

-- Which criteria the allocation uses, and in what order. Two are seeded:
-- LANE_MATCH picks carriers by origin branch + destination branch + vehicle type; PRIORITY_ORDER bids the
-- lowest priority number first and moves to the next one when that whole group has expired or rejected.
CREATE SEQUENCE bid_allocation_criteria_code_seq;
CREATE TABLE bid_allocation_criteria (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code TEXT NOT NULL UNIQUE DEFAULT next_prefixed_code('BAC', 'bid_allocation_criteria_code_seq'),
    criteria_type TEXT,
    name TEXT,
    description TEXT,
    sequence INTEGER,
    is_active BOOLEAN DEFAULT true,
    created_by TEXT,
    updated_by TEXT,
    created_at TIMESTAMPTZ DEFAULT now(),
    updated_at TIMESTAMPTZ DEFAULT now(),
    CONSTRAINT bid_allocation_criteria_code_format CHECK (code ~ '^BAC-[0-9]{6,}$'),
    CONSTRAINT bid_allocation_criteria_type_check CHECK (criteria_type IS NULL OR criteria_type IN ('LANE_MATCH', 'PRIORITY_ORDER'))
);
CREATE UNIQUE INDEX bid_allocation_criteria_type_key ON bid_allocation_criteria (criteria_type);
CREATE TRIGGER bid_allocation_criteria_code_immutable BEFORE UPDATE ON bid_allocation_criteria FOR EACH ROW EXECUTE FUNCTION reject_code_change();
INSERT INTO bid_allocation_criteria (criteria_type, name, description, sequence, created_by, updated_by) VALUES
    ('LANE_MATCH', 'Lane match', 'Send bids to carriers set up for the request''s origin branch, destination branch and vehicle type.', 1, 'system', 'system'),
    ('PRIORITY_ORDER', 'Priority order', 'Bid the lowest priority number first; move to the next priority when every bid of the current one has expired or been rejected.', 2, 'system', 'system');

COMMIT;
