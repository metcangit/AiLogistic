BEGIN;

-- Vendors are user accounts that answer booking bids for a carrier.
ALTER TABLE users DROP CONSTRAINT users_role_valid;
ALTER TABLE users ADD CONSTRAINT users_role_valid CHECK (role IN ('admin', 'manager', 'dispatcher', 'driver', 'customer', 'vendor'));

-- Fleet data the booking flow checks against: who can supply which vehicle type,
-- and which vehicles and drivers a vendor may put on a confirmed booking.

CREATE SEQUENCE vehicle_types_code_seq;
CREATE TABLE vehicle_types (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code TEXT NOT NULL UNIQUE DEFAULT next_prefixed_code('VTY', 'vehicle_types_code_seq'),
    name TEXT,
    description TEXT,
    is_active BOOLEAN DEFAULT true,
    created_by TEXT,
    updated_by TEXT,
    created_at TIMESTAMPTZ DEFAULT now(),
    updated_at TIMESTAMPTZ DEFAULT now(),
    CONSTRAINT vehicle_types_code_format CHECK (code ~ '^VTY-[0-9]{6,}$')
);
CREATE UNIQUE INDEX vehicle_types_name_key ON vehicle_types (lower(name));

CREATE SEQUENCE carriers_code_seq;
CREATE TABLE carriers (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code TEXT NOT NULL UNIQUE DEFAULT next_prefixed_code('CRR', 'carriers_code_seq'),
    name TEXT,
    contact_name TEXT,
    contact_phone TEXT,
    contact_email TEXT,
    address_code TEXT,
    is_active BOOLEAN DEFAULT true,
    created_by TEXT,
    updated_by TEXT,
    created_at TIMESTAMPTZ DEFAULT now(),
    updated_at TIMESTAMPTZ DEFAULT now(),
    CONSTRAINT carriers_code_format CHECK (code ~ '^CRR-[0-9]{6,}$')
);
CREATE UNIQUE INDEX carriers_name_key ON carriers (lower(name));

-- Links a vendor user account to the carrier it acts for. One carrier per user.
CREATE SEQUENCE carrier_users_code_seq;
CREATE TABLE carrier_users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code TEXT NOT NULL UNIQUE DEFAULT next_prefixed_code('CRU', 'carrier_users_code_seq'),
    carrier_code TEXT,
    user_code TEXT,
    created_by TEXT,
    updated_by TEXT,
    created_at TIMESTAMPTZ DEFAULT now(),
    updated_at TIMESTAMPTZ DEFAULT now(),
    CONSTRAINT carrier_users_code_format CHECK (code ~ '^CRU-[0-9]{6,}$')
);
CREATE UNIQUE INDEX carrier_users_user_key ON carrier_users (user_code);
CREATE INDEX carrier_users_carrier_idx ON carrier_users (carrier_code);

CREATE SEQUENCE vehicles_code_seq;
CREATE TABLE vehicles (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code TEXT NOT NULL UNIQUE DEFAULT next_prefixed_code('VEH', 'vehicles_code_seq'),
    registration_number TEXT,
    vehicle_type_code TEXT,
    carrier_code TEXT,
    is_active BOOLEAN DEFAULT true,
    created_by TEXT,
    updated_by TEXT,
    created_at TIMESTAMPTZ DEFAULT now(),
    updated_at TIMESTAMPTZ DEFAULT now(),
    CONSTRAINT vehicles_code_format CHECK (code ~ '^VEH-[0-9]{6,}$')
);
CREATE UNIQUE INDEX vehicles_registration_key ON vehicles (upper(registration_number));
CREATE INDEX vehicles_carrier_type_idx ON vehicles (carrier_code, vehicle_type_code);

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

-- How many vehicles of a type a carrier can supply in a period (from the design; not used by the demo flow yet).
CREATE SEQUENCE vehicle_capacities_code_seq;
CREATE TABLE vehicle_capacities (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code TEXT NOT NULL UNIQUE DEFAULT next_prefixed_code('VCP', 'vehicle_capacities_code_seq'),
    vehicle_type_code TEXT,
    carrier_code TEXT,
    count INTEGER,
    from_date DATE,
    to_date DATE,
    created_by TEXT,
    updated_by TEXT,
    created_at TIMESTAMPTZ DEFAULT now(),
    updated_at TIMESTAMPTZ DEFAULT now(),
    CONSTRAINT vehicle_capacities_code_format CHECK (code ~ '^VCP-[0-9]{6,}$'),
    CONSTRAINT vehicle_capacities_count_check CHECK (count IS NULL OR count >= 0),
    CONSTRAINT vehicle_capacities_period_check CHECK (from_date IS NULL OR to_date IS NULL OR from_date <= to_date)
);
CREATE INDEX vehicle_capacities_carrier_type_idx ON vehicle_capacities (carrier_code, vehicle_type_code);

CREATE TRIGGER vehicle_types_code_immutable BEFORE UPDATE ON vehicle_types FOR EACH ROW EXECUTE FUNCTION reject_code_change();
CREATE TRIGGER carriers_code_immutable BEFORE UPDATE ON carriers FOR EACH ROW EXECUTE FUNCTION reject_code_change();
CREATE TRIGGER carrier_users_code_immutable BEFORE UPDATE ON carrier_users FOR EACH ROW EXECUTE FUNCTION reject_code_change();
CREATE TRIGGER vehicles_code_immutable BEFORE UPDATE ON vehicles FOR EACH ROW EXECUTE FUNCTION reject_code_change();
CREATE TRIGGER drivers_code_immutable BEFORE UPDATE ON drivers FOR EACH ROW EXECUTE FUNCTION reject_code_change();
CREATE TRIGGER vehicle_capacities_code_immutable BEFORE UPDATE ON vehicle_capacities FOR EACH ROW EXECUTE FUNCTION reject_code_change();

COMMIT;
