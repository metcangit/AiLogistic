BEGIN;

-- Shared status lookup. Unlike other tables, a status code is a fixed key such as BR_PENDING_BID:
-- the API contract and the state machine name statuses by these keys, so they are seeded here, not generated.
CREATE TABLE statuses (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code TEXT NOT NULL UNIQUE,
    name TEXT,
    description TEXT,
    type TEXT,
    tone TEXT,
    sort_order INTEGER,
    created_by TEXT,
    updated_by TEXT,
    created_at TIMESTAMPTZ DEFAULT now(),
    updated_at TIMESTAMPTZ DEFAULT now(),
    CONSTRAINT statuses_code_format CHECK (code ~ '^(BR|BB|BCR)_[A-Z_]+$')
);
CREATE INDEX statuses_type_idx ON statuses (type);
CREATE TRIGGER statuses_code_immutable BEFORE UPDATE ON statuses FOR EACH ROW EXECUTE FUNCTION reject_code_change();

INSERT INTO statuses (code, name, type, tone, sort_order, created_by, updated_by) VALUES
    ('BR_PENDING_BID', 'Pending', 'BOOKING_REQUEST', 'warn', 10, 'system', 'system'),
    ('BR_PENDING_APPROVAL', 'Pending for approval', 'BOOKING_REQUEST', 'info', 20, 'system', 'system'),
    ('BR_VEHICLE_INFO_PENDING', 'Vehicle info pending', 'BOOKING_REQUEST', 'violet', 30, 'system', 'system'),
    ('BR_CONFIRMED', 'Booking confirmed', 'BOOKING_REQUEST', 'good', 40, 'system', 'system'),
    ('BR_REJECTED', 'Rejected', 'BOOKING_REQUEST', 'crit', 50, 'system', 'system'),
    ('BR_EXPIRED', 'Expired', 'BOOKING_REQUEST', 'mute', 60, 'system', 'system'),
    ('BR_CANCELLED', 'Cancelled', 'BOOKING_REQUEST', 'mute', 70, 'system', 'system'),
    ('BB_PENDING', 'Pending', 'BOOKING_BID', 'warn', 10, 'system', 'system'),
    ('BB_ACCEPTED', 'Accepted', 'BOOKING_BID', 'info', 20, 'system', 'system'),
    ('BB_APPROVED', 'Approved', 'BOOKING_BID', 'violet', 30, 'system', 'system'),
    ('BB_CONFIRMED', 'Confirmed', 'BOOKING_BID', 'good', 40, 'system', 'system'),
    ('BB_REJECTED', 'Rejected', 'BOOKING_BID', 'crit', 50, 'system', 'system'),
    ('BB_EXPIRED', 'Expired', 'BOOKING_BID', 'mute', 60, 'system', 'system'),
    ('BB_CANCELLED', 'Cancelled', 'BOOKING_BID', 'mute', 70, 'system', 'system'),
    ('BCR_PENDING', 'Pending', 'BOOKING_CHANGE_REQUEST', 'warn', 10, 'system', 'system'),
    ('BCR_APPROVED', 'Approved', 'BOOKING_CHANGE_REQUEST', 'good', 20, 'system', 'system'),
    ('BCR_REJECTED', 'Rejected', 'BOOKING_CHANGE_REQUEST', 'crit', 30, 'system', 'system');

CREATE SEQUENCE booking_requests_code_seq;
CREATE TABLE booking_requests (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code TEXT NOT NULL UNIQUE DEFAULT next_prefixed_code('BKR', 'booking_requests_code_seq'),
    origin_branch_code TEXT,
    destination_branch_code TEXT,
    customer_code TEXT,
    vehicle_type_code TEXT,
    appointment_time TIMESTAMPTZ,
    delivery_time TIMESTAMPTZ,
    base_rate NUMERIC(12,2),
    bid_mode TEXT,
    max_bid_responses INTEGER DEFAULT 1,
    approval_mode TEXT,
    bid_expires_at TIMESTAMPTZ,
    vehicle_info_due_at TIMESTAMPTZ,
    status_code TEXT,
    version INTEGER DEFAULT 1,
    additional_data JSONB,
    created_by TEXT,
    updated_by TEXT,
    created_at TIMESTAMPTZ DEFAULT now(),
    updated_at TIMESTAMPTZ DEFAULT now(),
    CONSTRAINT booking_requests_code_format CHECK (code ~ '^BKR-[0-9]{6,}$'),
    CONSTRAINT booking_requests_bid_mode_check CHECK (bid_mode IS NULL OR bid_mode IN ('ACCEPT_ONLY', 'ACCEPT_WITH_RATE')),
    CONSTRAINT booking_requests_approval_mode_check CHECK (approval_mode IS NULL OR approval_mode IN ('MANUAL', 'AUTO_FIRST_ACCEPT', 'AUTO_LOWEST_RATE')),
    CONSTRAINT booking_requests_base_rate_check CHECK (base_rate IS NULL OR base_rate > 0)
);
CREATE INDEX booking_requests_status_idx ON booking_requests (status_code);
CREATE INDEX booking_requests_origin_idx ON booking_requests (origin_branch_code);
CREATE INDEX booking_requests_destination_idx ON booking_requests (destination_branch_code);
CREATE INDEX booking_requests_customer_idx ON booking_requests (customer_code);
CREATE INDEX booking_requests_open_deadline_idx ON booking_requests (bid_expires_at)
    WHERE status_code IN ('BR_PENDING_BID', 'BR_PENDING_APPROVAL');

CREATE SEQUENCE booking_bids_code_seq;
CREATE TABLE booking_bids (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code TEXT NOT NULL UNIQUE DEFAULT next_prefixed_code('BKB', 'booking_bids_code_seq'),
    booking_request_code TEXT,
    vendor_code TEXT,
    status_code TEXT,
    vehicle_code TEXT,
    driver_code TEXT,
    helper_driver_code TEXT,
    rate NUMERIC(12,2),
    rank INTEGER,
    response_count INTEGER DEFAULT 0,
    is_approved BOOLEAN DEFAULT false,
    approved_by TEXT,
    approved_at TIMESTAMPTZ,
    responded_at TIMESTAMPTZ,
    version INTEGER DEFAULT 1,
    proposed_changes JSONB,
    additional_data JSONB,
    created_by TEXT,
    updated_by TEXT,
    created_at TIMESTAMPTZ DEFAULT now(),
    updated_at TIMESTAMPTZ DEFAULT now(),
    CONSTRAINT booking_bids_code_format CHECK (code ~ '^BKB-[0-9]{6,}$'),
    CONSTRAINT booking_bids_rate_check CHECK (rate IS NULL OR rate > 0)
);
-- One bid per vendor and request.
CREATE UNIQUE INDEX booking_bids_request_vendor_key ON booking_bids (booking_request_code, vendor_code);
CREATE INDEX booking_bids_vendor_idx ON booking_bids (vendor_code, status_code);
CREATE INDEX booking_bids_status_idx ON booking_bids (status_code);

CREATE SEQUENCE booking_bid_responses_code_seq;
CREATE TABLE booking_bid_responses (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code TEXT NOT NULL UNIQUE DEFAULT next_prefixed_code('BBR', 'booking_bid_responses_code_seq'),
    booking_bid_code TEXT,
    sequence INTEGER,
    rate NUMERIC(12,2),
    rank INTEGER,
    created_by TEXT,
    updated_by TEXT,
    created_at TIMESTAMPTZ DEFAULT now(),
    updated_at TIMESTAMPTZ DEFAULT now(),
    CONSTRAINT booking_bid_responses_code_format CHECK (code ~ '^BBR-[0-9]{6,}$')
);
CREATE UNIQUE INDEX booking_bid_responses_bid_sequence_key ON booking_bid_responses (booking_bid_code, sequence);

-- Held back from the 16 Dec demo: table only, no endpoints yet.
CREATE SEQUENCE booking_change_requests_code_seq;
CREATE TABLE booking_change_requests (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code TEXT NOT NULL UNIQUE DEFAULT next_prefixed_code('BCR', 'booking_change_requests_code_seq'),
    booking_request_code TEXT,
    current_values JSONB,
    proposed_values JSONB,
    status_code TEXT,
    is_approved BOOLEAN DEFAULT false,
    created_by TEXT,
    updated_by TEXT,
    created_at TIMESTAMPTZ DEFAULT now(),
    updated_at TIMESTAMPTZ DEFAULT now(),
    CONSTRAINT booking_change_requests_code_format CHECK (code ~ '^BCR-[0-9]{6,}$')
);
CREATE INDEX booking_change_requests_request_idx ON booking_change_requests (booking_request_code);

CREATE SEQUENCE booking_histories_code_seq;
CREATE TABLE booking_histories (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code TEXT NOT NULL UNIQUE DEFAULT next_prefixed_code('BKH', 'booking_histories_code_seq'),
    booking_request_code TEXT,
    booking_bid_code TEXT,
    status_code TEXT,
    remarks TEXT,
    description TEXT,
    created_by TEXT,
    updated_by TEXT,
    created_at TIMESTAMPTZ DEFAULT now(),
    updated_at TIMESTAMPTZ DEFAULT now(),
    CONSTRAINT booking_histories_code_format CHECK (code ~ '^BKH-[0-9]{6,}$')
);
CREATE INDEX booking_histories_request_idx ON booking_histories (booking_request_code, created_at);
CREATE INDEX booking_histories_bid_idx ON booking_histories (booking_bid_code);

-- A repeated write with the same Idempotency-Key returns the first answer.
CREATE SEQUENCE idempotency_keys_code_seq;
CREATE TABLE idempotency_keys (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code TEXT NOT NULL UNIQUE DEFAULT next_prefixed_code('IDK', 'idempotency_keys_code_seq'),
    key TEXT,
    user_code TEXT,
    request_hash TEXT,
    response_status INTEGER,
    response_body JSONB,
    created_by TEXT,
    updated_by TEXT,
    created_at TIMESTAMPTZ DEFAULT now(),
    updated_at TIMESTAMPTZ DEFAULT now(),
    CONSTRAINT idempotency_keys_code_format CHECK (code ~ '^IDK-[0-9]{6,}$')
);
CREATE UNIQUE INDEX idempotency_keys_user_key ON idempotency_keys (user_code, key);
CREATE INDEX idempotency_keys_created_idx ON idempotency_keys (created_at);

CREATE TRIGGER booking_requests_code_immutable BEFORE UPDATE ON booking_requests FOR EACH ROW EXECUTE FUNCTION reject_code_change();
CREATE TRIGGER booking_bids_code_immutable BEFORE UPDATE ON booking_bids FOR EACH ROW EXECUTE FUNCTION reject_code_change();
CREATE TRIGGER booking_bid_responses_code_immutable BEFORE UPDATE ON booking_bid_responses FOR EACH ROW EXECUTE FUNCTION reject_code_change();
CREATE TRIGGER booking_change_requests_code_immutable BEFORE UPDATE ON booking_change_requests FOR EACH ROW EXECUTE FUNCTION reject_code_change();
CREATE TRIGGER booking_histories_code_immutable BEFORE UPDATE ON booking_histories FOR EACH ROW EXECUTE FUNCTION reject_code_change();
CREATE TRIGGER idempotency_keys_code_immutable BEFORE UPDATE ON idempotency_keys FOR EACH ROW EXECUTE FUNCTION reject_code_change();

COMMIT;
