BEGIN;

-- Supply defaults for configs created after this flag became the only booking setting.
UPDATE booking_types
SET allocation_mode = CASE WHEN allow_vendor_bidding IS FALSE THEN 'ACCEPT_ONLY' ELSE 'ACCEPT_WITH_RATE' END,
    approval_mode = 'MANUAL',
    max_bid_responses = CASE WHEN allow_vendor_bidding IS FALSE THEN 1 ELSE 3 END,
    request_expiry_min = 60,
    bid_expiry_min = 15,
    vehicle_details_required = true,
    vehicle_details_due_hours = 6
WHERE allocation_mode IS NULL;

ALTER TABLE booking_types DROP COLUMN allow_vendor_bidding;

COMMIT;
