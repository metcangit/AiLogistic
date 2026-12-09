BEGIN;

CREATE SEQUENCE statuses_code_seq;
CREATE TABLE statuses (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code TEXT NOT NULL UNIQUE DEFAULT next_prefixed_code('STS', 'statuses_code_seq'),
    name TEXT,
    description TEXT,
    type TEXT,
    is_active BOOLEAN DEFAULT true,
    created_by TEXT,
    updated_by TEXT,
    created_at TIMESTAMPTZ DEFAULT now(),
    updated_at TIMESTAMPTZ DEFAULT now(),
    CONSTRAINT statuses_code_format CHECK (code ~ '^STS-[0-9]{6,}$'),
    CONSTRAINT statuses_type_valid CHECK (type IN (
        'BOOKING_REQUEST', 'BOOKING_BID', 'BOOKING_CHANGE_REQUEST', 'BOOKING_HISTORY'
    ))
);
CREATE UNIQUE INDEX statuses_type_name_key ON statuses (type, lower(name));
CREATE INDEX statuses_type_idx ON statuses (type);
CREATE TRIGGER statuses_code_immutable
    BEFORE UPDATE ON statuses FOR EACH ROW EXECUTE FUNCTION reject_code_change();

INSERT INTO statuses (type, name, created_by, updated_by)
VALUES
    ('BOOKING_REQUEST', 'DRAFT', 'system', 'system'),
    ('BOOKING_REQUEST', 'OPEN', 'system', 'system'),
    ('BOOKING_REQUEST', 'AWARDED', 'system', 'system'),
    ('BOOKING_REQUEST', 'CANCELLED', 'system', 'system'),
    ('BOOKING_REQUEST', 'COMPLETED', 'system', 'system'),
    ('BOOKING_BID', 'SUBMITTED', 'system', 'system'),
    ('BOOKING_BID', 'ACCEPTED', 'system', 'system'),
    ('BOOKING_BID', 'REJECTED', 'system', 'system'),
    ('BOOKING_BID', 'WITHDRAWN', 'system', 'system'),
    ('BOOKING_CHANGE_REQUEST', 'PENDING', 'system', 'system'),
    ('BOOKING_CHANGE_REQUEST', 'APPROVED', 'system', 'system'),
    ('BOOKING_CHANGE_REQUEST', 'REJECTED', 'system', 'system'),
    ('BOOKING_HISTORY', 'CREATED', 'system', 'system'),
    ('BOOKING_HISTORY', 'UPDATED', 'system', 'system'),
    ('BOOKING_HISTORY', 'STATUS_CHANGED', 'system', 'system'),
    ('BOOKING_HISTORY', 'BID_PLACED', 'system', 'system'),
    ('BOOKING_HISTORY', 'RATE_UPDATED', 'system', 'system')
ON CONFLICT (type, lower(name)) DO NOTHING;

COMMIT;
