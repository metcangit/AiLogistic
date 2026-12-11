BEGIN;

ALTER TABLE booking_requests DROP COLUMN support_bidding;
ALTER TABLE booking_types DROP COLUMN support_bidding;
-- Keep the status if any booking or history row already uses it.
DELETE FROM statuses s WHERE s.type = 'BOOKING_REQUEST' AND s.name = 'BR_PENDING_ALLOCATION'
    AND NOT EXISTS (SELECT 1 FROM booking_requests q WHERE q.status_code = s.code)
    AND NOT EXISTS (SELECT 1 FROM booking_histories h WHERE h.status_code = s.code);

COMMIT;
