-- Branches whose city code has no city.
SELECT b.code AS branch_code, b.city_code
FROM branches AS b
LEFT JOIN cities AS c ON c.code = b.city_code
WHERE b.city_code IS NOT NULL AND c.code IS NULL
ORDER BY b.code;

-- Users whose home branch code has no branch.
SELECT u.code AS user_code, u.branch_code
FROM users AS u
LEFT JOIN branches AS b ON b.code = u.branch_code
WHERE u.branch_code IS NOT NULL AND b.code IS NULL
ORDER BY u.code;

-- Refresh tokens whose user code has no user.
SELECT rt.code AS token_code, rt.user_code
FROM refresh_tokens AS rt
LEFT JOIN users AS u ON u.code = rt.user_code
WHERE u.code IS NULL
ORDER BY rt.code;

-- Assignments whose user or branch code has no matching row.
SELECT ub.code AS assignment_code, ub.user_code, ub.branch_code,
       (u.code IS NULL) AS missing_user, (b.code IS NULL) AS missing_branch
FROM user_branches AS ub
LEFT JOIN users AS u ON u.code = ub.user_code
LEFT JOIN branches AS b ON b.code = ub.branch_code
WHERE u.code IS NULL OR b.code IS NULL
ORDER BY ub.code;

-- Users with more than one stored default assignment.
SELECT user_code, count(*) AS default_count
FROM user_branches
WHERE is_default = true
GROUP BY user_code
HAVING count(*) > 1
ORDER BY user_code;

-- Branches whose address code has no address.
SELECT b.code AS branch_code, b.address_code
FROM branches AS b
LEFT JOIN addresses AS a ON a.code = b.address_code
WHERE b.address_code IS NOT NULL AND a.code IS NULL
ORDER BY b.code;

-- Addresses whose city code has no city.
SELECT a.code AS address_code, a.city_code
FROM addresses AS a
LEFT JOIN cities AS c ON c.code = a.city_code
WHERE a.city_code IS NOT NULL AND c.code IS NULL
ORDER BY a.code;

-- Every populated carrier code is an orphan until Step 16 creates carriers.
-- Defer parsing the carrier join until the table exists.
SELECT u.code AS user_code, u.carrier_code
FROM users AS u
WHERE u.carrier_code IS NOT NULL AND to_regclass('carriers') IS NULL
UNION ALL
SELECT orphan.user_code, orphan.carrier_code
FROM XMLTABLE('/table/row' PASSING CASE WHEN to_regclass('carriers') IS NOT NULL THEN
    query_to_xml('SELECT u.code AS user_code, u.carrier_code
                  FROM users AS u LEFT JOIN carriers AS c ON c.code = u.carrier_code
                  WHERE u.carrier_code IS NOT NULL AND c.code IS NULL', false, false, '')
END COLUMNS user_code TEXT, carrier_code TEXT) AS orphan
ORDER BY user_code;

-- Status references
-- Add a LEFT JOIN to statuses for each table that introduces a status_code,
-- and report rows with a non-null status_code and no matching status.

-- Booking requests whose selected configuration no longer exists.
SELECT r.code AS booking_request_code, r.booking_type_code
FROM booking_requests AS r
LEFT JOIN booking_types AS t ON t.code = r.booking_type_code
WHERE r.booking_type_code IS NOT NULL AND t.code IS NULL
ORDER BY r.code;

-- Custom booking settings whose field definition does not exist.
SELECT t.code AS booking_type_code, entry.field_code
FROM booking_types AS t
CROSS JOIN LATERAL jsonb_object_keys(t.custom_settings) AS entry(field_code)
LEFT JOIN booking_config_fields AS f ON f.code = entry.field_code AND f.setting_key IS NULL
WHERE f.code IS NULL
ORDER BY t.code, entry.field_code;

-- Allocation rules must refer to existing records when scoped.
SELECT r.code, r.vehicle_type_code
FROM bid_allocation_rules r LEFT JOIN vehicle_types t ON t.code = r.vehicle_type_code
WHERE r.vehicle_type_code IS NOT NULL AND t.code IS NULL;

SELECT r.code, r.origin_branch_code, r.destination_branch_code
FROM bid_allocation_rules r
LEFT JOIN branches o ON o.code = r.origin_branch_code
LEFT JOIN branches d ON d.code = r.destination_branch_code
WHERE (r.origin_branch_code IS NOT NULL AND o.code IS NULL)
   OR (r.destination_branch_code IS NOT NULL AND d.code IS NULL);

SELECT r.code, r.customer_code
FROM bid_allocation_rules r LEFT JOIN users u ON u.code = r.customer_code AND u.role = 'customer'
WHERE r.customer_code IS NOT NULL AND u.code IS NULL;

SELECT q.code, q.allocation_rule_code
FROM booking_requests q LEFT JOIN bid_allocation_rules r ON r.code = q.allocation_rule_code
WHERE q.allocation_rule_code IS NOT NULL AND r.code IS NULL;

-- The allocated bid must belong to the allocation's booking.
SELECT a.code, a.booking_request_code, a.booking_bid_code, a.allocation_rule_code
FROM booking_bid_allocations a
LEFT JOIN booking_requests q ON q.code = a.booking_request_code
LEFT JOIN booking_bids b ON b.code = a.booking_bid_code AND b.booking_request_code = a.booking_request_code
LEFT JOIN bid_allocation_rules r ON r.code = a.allocation_rule_code
WHERE q.code IS NULL OR b.code IS NULL OR r.code IS NULL;

SELECT booking_request_code, count(*) FROM booking_bid_allocations
WHERE status = 'ACTIVE' GROUP BY booking_request_code HAVING count(*) > 1;

SELECT count(*) FROM bid_allocation_rules
WHERE is_active IS TRUE AND is_default IS TRUE HAVING count(*) > 1;
