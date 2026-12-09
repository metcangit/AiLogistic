BEGIN;

CREATE SEQUENCE cities_code_seq;
CREATE TABLE cities (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code TEXT NOT NULL UNIQUE DEFAULT ('CTY-' || lpad(nextval('cities_code_seq')::text, 6, '0')),
    name TEXT,
    state TEXT,
    country TEXT DEFAULT 'India',
    is_active BOOLEAN DEFAULT true,
    created_by TEXT,
    updated_by TEXT,
    created_at TIMESTAMPTZ DEFAULT now(),
    updated_at TIMESTAMPTZ DEFAULT now(),
    CONSTRAINT cities_code_format CHECK (code ~ '^CTY-[0-9]{6,}$')
);
CREATE UNIQUE INDEX cities_name_state_key ON cities (lower(name), lower(state));
CREATE INDEX cities_name_idx ON cities (name);

CREATE SEQUENCE branches_code_seq;
CREATE TABLE branches (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code TEXT NOT NULL UNIQUE DEFAULT ('BRN-' || lpad(nextval('branches_code_seq')::text, 6, '0')),
    name TEXT,
    city_code TEXT,
    timezone TEXT NOT NULL DEFAULT 'Asia/Kolkata',
    contact_name TEXT,
    contact_phone TEXT,
    contact_email TEXT,
    is_active BOOLEAN DEFAULT true,
    created_by TEXT,
    updated_by TEXT,
    created_at TIMESTAMPTZ DEFAULT now(),
    updated_at TIMESTAMPTZ DEFAULT now(),
    CONSTRAINT branches_code_format CHECK (code ~ '^BRN-[0-9]{6,}$')
);
CREATE INDEX branches_city_code_idx ON branches (city_code);

CREATE TRIGGER cities_code_immutable
    BEFORE UPDATE ON cities FOR EACH ROW EXECUTE FUNCTION reject_code_change();
CREATE TRIGGER branches_code_immutable
    BEFORE UPDATE ON branches FOR EACH ROW EXECUTE FUNCTION reject_code_change();

COMMIT;
