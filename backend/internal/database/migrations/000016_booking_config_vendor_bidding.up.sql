BEGIN;

ALTER TABLE booking_types ADD COLUMN allow_vendor_bidding BOOLEAN DEFAULT true;

UPDATE booking_types
SET allow_vendor_bidding = allocation_mode IS DISTINCT FROM 'ACCEPT_ONLY';

COMMIT;
