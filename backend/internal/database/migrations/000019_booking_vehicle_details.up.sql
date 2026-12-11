BEGIN;

-- Undo an earlier draft of this migration that added columns to booking_bids (only on local databases).
ALTER TABLE booking_bids
    DROP COLUMN IF EXISTS manual_vehicle_number,
    DROP COLUMN IF EXISTS manual_driver_name,
    DROP COLUMN IF EXISTS manual_driver_phone;

-- The vehicle and driver a vendor gives to confirm a booking: one row per confirmed bid.
-- Vehicle: always a fleet vehicle. vehicle_source MANUAL means the vendor typed the registration in; a new one is
-- added to the vendor's fleet (vehicles table) at that moment. Driver: a fleet driver (code) or typed in (MANUAL,
-- name and phone only). Number, name and phone are copied, so the booking keeps them if the fleet record changes later.
CREATE SEQUENCE booking_vehicle_details_code_seq;
CREATE TABLE booking_vehicle_details (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code TEXT NOT NULL UNIQUE DEFAULT next_prefixed_code('BVD', 'booking_vehicle_details_code_seq'),
    booking_bid_code TEXT NOT NULL UNIQUE,
    booking_request_code TEXT,
    vendor_code TEXT,
    vehicle_source TEXT NOT NULL CHECK (vehicle_source IN ('FLEET', 'MANUAL')),
    vehicle_code TEXT,
    vehicle_number TEXT CHECK (char_length(vehicle_number) BETWEEN 1 AND 30),
    driver_source TEXT NOT NULL CHECK (driver_source IN ('FLEET', 'MANUAL')),
    driver_code TEXT,
    driver_name TEXT CHECK (char_length(driver_name) BETWEEN 1 AND 100),
    driver_phone TEXT CHECK (char_length(driver_phone) BETWEEN 1 AND 30),
    helper_driver_code TEXT,
    helper_driver_name TEXT,
    created_by TEXT,
    updated_by TEXT,
    created_at TIMESTAMPTZ DEFAULT now(),
    updated_at TIMESTAMPTZ DEFAULT now(),
    CONSTRAINT booking_vehicle_details_code_format CHECK (code ~ '^BVD-[0-9]{6,}$'),
    CONSTRAINT booking_vehicle_details_vehicle_given CHECK (vehicle_code IS NOT NULL),
    CONSTRAINT booking_vehicle_details_driver_given CHECK (
        (driver_source = 'FLEET' AND driver_code IS NOT NULL)
        OR (driver_source = 'MANUAL' AND driver_code IS NULL AND driver_name IS NOT NULL AND driver_phone IS NOT NULL))
);
CREATE INDEX booking_vehicle_details_request_idx ON booking_vehicle_details (booking_request_code);
CREATE INDEX booking_vehicle_details_vendor_idx ON booking_vehicle_details (vendor_code);
CREATE TRIGGER booking_vehicle_details_code_immutable
    BEFORE UPDATE ON booking_vehicle_details FOR EACH ROW EXECUTE FUNCTION reject_code_change();

-- Bookings confirmed before this table existed.
INSERT INTO booking_vehicle_details (booking_bid_code, booking_request_code, vendor_code, vehicle_source, vehicle_code, vehicle_number,
    driver_source, driver_code, driver_name, driver_phone, helper_driver_code, helper_driver_name, created_by, updated_by, created_at, updated_at)
SELECT b.code, b.booking_request_code, b.vendor_code, 'FLEET', b.vehicle_code, v.registration_number,
    'FLEET', b.driver_code, d.full_name, NULLIF(d.phone, ''), b.helper_driver_code, hd.full_name,
    b.updated_by, b.updated_by, b.updated_at, b.updated_at
FROM booking_bids b
LEFT JOIN vehicles v ON v.code = b.vehicle_code
LEFT JOIN users d ON d.code = b.driver_code
LEFT JOIN users hd ON hd.code = b.helper_driver_code
WHERE b.vehicle_code IS NOT NULL AND b.driver_code IS NOT NULL;

COMMIT;
