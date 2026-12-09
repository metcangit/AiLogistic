BEGIN;

CREATE SEQUENCE addresses_code_seq;
CREATE TABLE addresses (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code TEXT NOT NULL UNIQUE DEFAULT next_prefixed_code('ADR', 'addresses_code_seq'),
    line1 TEXT,
    line2 TEXT,
    landmark TEXT,
    city_code TEXT,
    pincode TEXT,
    latitude NUMERIC(9,6),
    longitude NUMERIC(9,6),
    is_active BOOLEAN DEFAULT true,
    created_by TEXT,
    updated_by TEXT,
    created_at TIMESTAMPTZ DEFAULT now(),
    updated_at TIMESTAMPTZ DEFAULT now(),
    CONSTRAINT addresses_code_format CHECK (code ~ '^ADR-[0-9]{6,}$'),
    CONSTRAINT addresses_latitude_range CHECK (latitude BETWEEN -90 AND 90),
    CONSTRAINT addresses_longitude_range CHECK (longitude BETWEEN -180 AND 180)
);
CREATE INDEX addresses_city_code_idx ON addresses (city_code);
CREATE TRIGGER addresses_code_immutable
    BEFORE UPDATE ON addresses FOR EACH ROW EXECUTE FUNCTION reject_code_change();

ALTER TABLE branches ADD COLUMN address_code TEXT;
CREATE INDEX branches_address_code_idx ON branches (address_code);

ALTER TABLE users ADD COLUMN carrier_code TEXT;
CREATE INDEX users_carrier_code_idx ON users (carrier_code);
ALTER TABLE users DROP CONSTRAINT users_role_valid;
ALTER TABLE users ADD CONSTRAINT users_role_valid
    CHECK (role IN ('admin', 'manager', 'dispatcher', 'driver', 'customer', 'vendor'));

COMMIT;
