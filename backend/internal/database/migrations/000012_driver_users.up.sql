BEGIN;

-- Drivers are users with role driver (CLAUDE.md). A driver's users.carrier_code says which carrier
-- it drives for; booking_bids.driver_code and helper_driver_code hold USR codes from now on.
-- Rows of the old drivers table are carried over as accounts that cannot sign in until an admin sets
-- a real email and password.
ALTER TABLE users
    ADD COLUMN IF NOT EXISTS phone TEXT,
    ADD COLUMN IF NOT EXISTS license_number TEXT;

CREATE TEMP TABLE driver_map (old_code TEXT PRIMARY KEY, new_code TEXT NOT NULL) ON COMMIT DROP;
DO $$
DECLARE
    d RECORD;
    created TEXT;
BEGIN
    FOR d IN SELECT * FROM drivers ORDER BY code LOOP
        -- No login yet: an unusable password hash and a reserved .invalid address until an admin sets real ones.
        INSERT INTO users (email, password_hash, full_name, role, username, is_active, carrier_code,
                           phone, license_number, created_by, updated_by)
        VALUES (lower(d.code) || '@field-executive.invalid', '!', COALESCE(d.name, d.code), 'driver', lower(d.code),
                COALESCE(d.is_active, true), d.carrier_code, d.phone, d.license_number, 'system', 'system')
        RETURNING code INTO created;
        INSERT INTO driver_map VALUES (d.code, created);
    END LOOP;
END;
$$;
UPDATE booking_bids b SET driver_code = m.new_code FROM driver_map m WHERE b.driver_code = m.old_code;
UPDATE booking_bids b SET helper_driver_code = m.new_code FROM driver_map m WHERE b.helper_driver_code = m.old_code;
DROP TABLE IF EXISTS drivers;
DROP SEQUENCE IF EXISTS drivers_code_seq;

COMMIT;
