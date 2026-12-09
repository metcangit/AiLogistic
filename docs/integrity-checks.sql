-- Branches whose city code has no city.
SELECT b.code AS branch_code, b.city_code
FROM branches AS b
LEFT JOIN cities AS c ON c.code = b.city_code
WHERE b.city_code IS NOT NULL AND c.code IS NULL
ORDER BY b.code;

-- Users whose city code has no city.
SELECT u.code AS user_code, u.city_code
FROM users AS u
LEFT JOIN cities AS c ON c.code = u.city_code
WHERE u.city_code IS NOT NULL AND c.code IS NULL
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
