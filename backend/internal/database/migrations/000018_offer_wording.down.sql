BEGIN;

UPDATE booking_types SET name = 'Competitive Bidding', updated_by = 'system', updated_at = now()
WHERE name = 'Competitive rates'
  AND NOT EXISTS (SELECT 1 FROM booking_types WHERE lower(name) = 'competitive bidding');
UPDATE booking_requests SET booking_type_name = 'Competitive Bidding' WHERE booking_type_name = 'Competitive rates';
UPDATE booking_config_fields SET name = 'Allow vendor bidding', updated_by = 'system', updated_at = now()
WHERE setting_key = 'allowVendorBidding' AND name = 'Vendors set their own rates'
  AND NOT EXISTS (SELECT 1 FROM booking_config_fields WHERE lower(name) = 'allow vendor bidding');

COMMIT;
