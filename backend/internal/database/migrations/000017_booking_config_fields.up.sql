BEGIN;

CREATE SEQUENCE booking_config_fields_code_seq;
CREATE TABLE booking_config_fields (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code TEXT NOT NULL UNIQUE DEFAULT next_prefixed_code('BCF', 'booking_config_fields_code_seq'),
    name TEXT,
    setting_key TEXT UNIQUE CHECK (setting_key IN ('allowVendorBidding', 'isActive')),
    created_by TEXT,
    updated_by TEXT,
    created_at TIMESTAMPTZ DEFAULT now(),
    updated_at TIMESTAMPTZ DEFAULT now(),
    CONSTRAINT booking_config_fields_code_format CHECK (code ~ '^BCF-[0-9]{6,}$')
);

CREATE UNIQUE INDEX booking_config_fields_name_key ON booking_config_fields (lower(name));
CREATE TRIGGER booking_config_fields_code_immutable
    BEFORE UPDATE ON booking_config_fields FOR EACH ROW EXECUTE FUNCTION reject_code_change();

INSERT INTO booking_config_fields (name, setting_key, created_by, updated_by) VALUES
    ('Allow vendor bidding', 'allowVendorBidding', 'system', 'system'),
    ('Available for new bookings', 'isActive', 'system', 'system');

ALTER TABLE booking_types ADD COLUMN custom_settings JSONB DEFAULT '{}',
    ADD CONSTRAINT booking_types_custom_settings_check CHECK (
        jsonb_typeof(custom_settings) = 'object' AND octet_length(custom_settings::text) <= 65536
    );

COMMIT;
