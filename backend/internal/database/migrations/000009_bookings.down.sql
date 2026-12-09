BEGIN;
DROP TABLE IF EXISTS idempotency_keys, booking_histories, booking_change_requests, booking_bid_responses, booking_bids, booking_requests, statuses;
DROP SEQUENCE IF EXISTS idempotency_keys_code_seq, booking_histories_code_seq, booking_change_requests_code_seq, booking_bid_responses_code_seq, booking_bids_code_seq, booking_requests_code_seq;
COMMIT;
