BEGIN;

ALTER TABLE refresh_tokens
    DROP COLUMN updated_at,
    DROP COLUMN updated_by,
    DROP COLUMN created_by;

DROP INDEX users_city_code_idx;

ALTER TABLE users
    DROP COLUMN city_code,
    DROP COLUMN updated_by,
    DROP COLUMN created_by,
    DROP COLUMN username;

COMMIT;
