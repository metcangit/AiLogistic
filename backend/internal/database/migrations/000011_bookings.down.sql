BEGIN;
DROP TABLE IF EXISTS idempotency_keys, booking_histories, booking_change_requests, booking_bid_responses, booking_bids, booking_requests;
DROP SEQUENCE IF EXISTS idempotency_keys_code_seq, booking_histories_code_seq, booking_change_requests_code_seq, booking_bid_responses_code_seq, booking_bids_code_seq, booking_requests_code_seq;
DROP FUNCTION IF EXISTS status_code_of(TEXT), status_name(TEXT);
-- Put back the statuses 000009_statuses seeded.
DELETE FROM statuses WHERE name LIKE 'BR\_%' OR name LIKE 'BB\_%' OR name LIKE 'BCR\_%';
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
    ('BOOKING_CHANGE_REQUEST', 'REJECTED', 'system', 'system')
ON CONFLICT (type, lower(name)) DO NOTHING;
COMMIT;
