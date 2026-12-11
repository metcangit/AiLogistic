BEGIN;

ALTER TABLE booking_types ADD COLUMN support_bidding BOOLEAN DEFAULT true;
ALTER TABLE booking_requests ADD COLUMN support_bidding BOOLEAN DEFAULT true;

INSERT INTO statuses (type, name, description, created_by, updated_by)
VALUES ('BOOKING_REQUEST', 'BR_PENDING_ALLOCATION', 'Ready for allocation', 'system', 'system')
ON CONFLICT (type, lower(name)) DO NOTHING;

UPDATE booking_requests q SET support_bidding = false
WHERE q.status_code = status_code_of('BR_PENDING_ALLOCATION')
   OR EXISTS (SELECT 1 FROM booking_histories h
       WHERE h.booking_request_code = q.code AND h.description = 'Request created; ready for allocation');

COMMIT;
