BEGIN;

CREATE SEQUENCE booking_types_code_seq;
CREATE TABLE booking_types (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code TEXT NOT NULL UNIQUE DEFAULT next_prefixed_code('BTY', 'booking_types_code_seq'),
    name TEXT,
    allocation_mode TEXT CHECK (allocation_mode IN ('ACCEPT_WITH_RATE', 'ACCEPT_ONLY')),
    approval_mode TEXT CHECK (approval_mode IN ('MANUAL', 'AUTO_FIRST_ACCEPT', 'AUTO_LOWEST_RATE')),
    max_bid_responses INTEGER CHECK (max_bid_responses BETWEEN 1 AND 20),
    request_expiry_min INTEGER CHECK (request_expiry_min BETWEEN 1 AND 10080),
    bid_expiry_min INTEGER CHECK (bid_expiry_min BETWEEN 1 AND 10080),
    vehicle_details_required BOOLEAN DEFAULT true,
    vehicle_details_due_hours INTEGER CHECK (vehicle_details_due_hours BETWEEN 1 AND 168),
    is_active BOOLEAN DEFAULT true,
    created_by TEXT,
    updated_by TEXT,
    created_at TIMESTAMPTZ DEFAULT now(),
    updated_at TIMESTAMPTZ DEFAULT now(),
    CONSTRAINT booking_types_code_format CHECK (code ~ '^BTY-[0-9]{6,}$'),
    CONSTRAINT booking_types_fixed_rate_rules CHECK (
        allocation_mode <> 'ACCEPT_ONLY' OR (approval_mode <> 'AUTO_LOWEST_RATE' AND max_bid_responses = 1)
    )
);

CREATE UNIQUE INDEX booking_types_name_key ON booking_types (lower(name));
CREATE TRIGGER booking_types_code_immutable
    BEFORE UPDATE ON booking_types FOR EACH ROW EXECUTE FUNCTION reject_code_change();

INSERT INTO booking_types (name, allocation_mode, approval_mode, max_bid_responses, request_expiry_min,
    bid_expiry_min, vehicle_details_required, vehicle_details_due_hours, created_by, updated_by)
VALUES
    ('Competitive Bidding', 'ACCEPT_WITH_RATE', 'MANUAL', 3, 60, 15, true, 6, 'system', 'system'),
    ('Fixed-Rate Offer', 'ACCEPT_ONLY', 'MANUAL', 1, 60, 15, true, 6, 'system', 'system');

ALTER TABLE booking_requests
    ADD COLUMN booking_type_code TEXT,
    ADD COLUMN booking_type_name TEXT,
    ADD COLUMN bid_expiry_in_min INTEGER CHECK (bid_expiry_in_min BETWEEN 1 AND 10080),
    ADD COLUMN vehicle_details_required BOOLEAN,
    ADD COLUMN vehicle_details_due_hours INTEGER CHECK (vehicle_details_due_hours BETWEEN 1 AND 168);

CREATE INDEX booking_requests_booking_type_idx ON booking_requests (booking_type_code);

COMMIT;
