BEGIN;

-- Screens say "offer", not "bid". Rename the seeded booking configs and setting; names someone already changed stay.
UPDATE booking_types SET name = 'Competitive rates', updated_by = 'system', updated_at = now()
WHERE name = 'Competitive Bidding'
  AND NOT EXISTS (SELECT 1 FROM booking_types WHERE lower(name) = 'competitive rates');
UPDATE booking_requests SET booking_type_name = 'Competitive rates' WHERE booking_type_name = 'Competitive Bidding';
UPDATE booking_config_fields SET name = 'Vendors set their own rates', updated_by = 'system', updated_at = now()
WHERE setting_key = 'allowVendorBidding' AND name = 'Allow vendor bidding'
  AND NOT EXISTS (SELECT 1 FROM booking_config_fields WHERE lower(name) = 'vendors set their own rates');

COMMIT;
