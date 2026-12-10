BEGIN;

ALTER TABLE booking_requests
    DROP COLUMN booking_type_code,
    DROP COLUMN booking_type_name,
    DROP COLUMN bid_expiry_in_min,
    DROP COLUMN vehicle_details_required,
    DROP COLUMN vehicle_details_due_hours;

DROP TRIGGER booking_types_code_immutable ON booking_types;
DROP TABLE booking_types;
DROP SEQUENCE booking_types_code_seq;

COMMIT;
