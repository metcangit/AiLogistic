BEGIN;

UPDATE booking_types t
SET name = v.old_name, updated_by = 'system', updated_at = now()
FROM (VALUES
    ('BTY-000001', 'Competitive rates', 'Vendor-priced offers'),
    ('BTY-000002', 'Fixed-Rate Offer', 'Fixed-price offers')
) AS v(code, old_name, new_name)
WHERE t.code = v.code AND t.name = v.new_name
  AND NOT EXISTS (SELECT 1 FROM booking_types other WHERE lower(other.name) = lower(v.old_name));

COMMIT;
