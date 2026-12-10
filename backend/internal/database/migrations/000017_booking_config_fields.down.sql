BEGIN;

ALTER TABLE booking_types DROP COLUMN custom_settings;
DROP TRIGGER booking_config_fields_code_immutable ON booking_config_fields;
DROP TABLE booking_config_fields;
DROP SEQUENCE booking_config_fields_code_seq;

COMMIT;
