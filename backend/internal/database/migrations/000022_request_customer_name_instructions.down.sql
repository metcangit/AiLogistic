BEGIN;

ALTER TABLE booking_requests
    DROP COLUMN IF EXISTS special_instructions,
    DROP COLUMN IF EXISTS customer_name;

COMMIT;
