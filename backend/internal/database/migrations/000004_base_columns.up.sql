BEGIN;

ALTER TABLE users
    ADD COLUMN username TEXT UNIQUE,
    ADD COLUMN created_by TEXT,
    ADD COLUMN updated_by TEXT,
    ADD COLUMN city_code TEXT;

DO $$
DECLARE
    account RECORD;
    candidate TEXT;
    suffix TEXT;
    attempt INTEGER;
BEGIN
    -- Reserve the preferred names before assigning suffixes to duplicates.
    FOR account IN
        WITH local_names AS (
            SELECT code, left(regexp_replace(lower(regexp_replace(email, '@[^@]*$', '')), '[^a-z0-9._-]', '-', 'g'), 30) AS local_name
            FROM users
        ), preferred_names AS (
            SELECT code, rpad(local_name, greatest(length(local_name), 3), '_') AS preferred
            FROM local_names
        )
        SELECT code, preferred
        FROM preferred_names
        ORDER BY row_number() OVER (PARTITION BY preferred ORDER BY code), code
    LOOP
        candidate := account.preferred;
        attempt := 0;
        WHILE EXISTS (SELECT FROM users WHERE username = candidate) LOOP
            suffix := '-' || right(lower(account.code), 18);
            IF attempt > 0 THEN
                suffix := suffix || '-' || attempt::text;
            END IF;
            candidate := left(account.preferred, 30 - length(suffix)) || suffix;
            attempt := attempt + 1;
        END LOOP;
        UPDATE users SET username = candidate WHERE code = account.code;
    END LOOP;
END;
$$;

ALTER TABLE users
    ALTER COLUMN username SET NOT NULL,
    ADD CONSTRAINT users_username_lowercase CHECK (username = lower(username));

CREATE INDEX users_city_code_idx ON users (city_code);

ALTER TABLE refresh_tokens
    ADD COLUMN created_by TEXT,
    ADD COLUMN updated_by TEXT,
    ADD COLUMN updated_at TIMESTAMPTZ;

UPDATE refresh_tokens SET updated_at = COALESCE(revoked_at, created_at);

ALTER TABLE refresh_tokens
    ALTER COLUMN updated_at SET DEFAULT now(),
    ALTER COLUMN updated_at SET NOT NULL;

COMMIT;
