BEGIN;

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

ALTER TABLE users DROP COLUMN IF EXISTS license_number, DROP COLUMN IF EXISTS phone;

COMMIT;
