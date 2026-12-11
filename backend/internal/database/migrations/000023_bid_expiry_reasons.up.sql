BEGIN;

-- Why a request or an offer closed without a booking. The code is the stable key the booking flow uses;
-- name and description are what the screens show and can be reworded. A switched-off reason is not recorded.
CREATE TABLE bid_expiry_reasons (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code TEXT NOT NULL UNIQUE CHECK (code ~ '^[A-Z][A-Z_]{2,40}$'),
    name TEXT NOT NULL CHECK (char_length(name) BETWEEN 1 AND 100),
    description TEXT CHECK (char_length(description) <= 500),
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_by TEXT,
    updated_by TEXT,
    created_at TIMESTAMPTZ DEFAULT now(),
    updated_at TIMESTAMPTZ DEFAULT now()
);
CREATE TRIGGER bid_expiry_reasons_code_immutable
    BEFORE UPDATE ON bid_expiry_reasons FOR EACH ROW EXECUTE FUNCTION reject_code_change();

INSERT INTO bid_expiry_reasons (code, name, description, created_by, updated_by) VALUES
    ('NO_VENDOR_ACCEPTED', 'No vendor accepted', 'Every carrier asked declined or let the offer run out, and no priority was left.', 'system', 'system'),
    ('DEADLINE_PASSED', 'Deadline passed', 'The offer or the request reached its closing time without an accepted offer.', 'system', 'system'),
    ('REQUEST_CANCELLED', 'Request cancelled', 'The dispatcher cancelled the request.', 'system', 'system'),
    ('NO_CAPACITY', 'No capacity available', 'The carriers left had no free vehicle of the type on the pickup day.', 'system', 'system'),
    ('VEHICLE_DETAILS_NOT_SUBMITTED', 'Vehicle details not submitted', 'The approved carrier did not send the vehicle and driver in time, so the request was cancelled.', 'system', 'system');

ALTER TABLE booking_requests ADD COLUMN expiry_reason_code TEXT;
ALTER TABLE booking_bids ADD COLUMN expiry_reason_code TEXT;

COMMIT;
