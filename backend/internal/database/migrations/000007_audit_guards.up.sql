BEGIN;

CREATE FUNCTION next_prefixed_code(prefix TEXT, code_sequence REGCLASS) RETURNS TEXT
LANGUAGE sql VOLATILE STRICT
AS $$
    SELECT prefix || '-' || lpad(value, greatest(6, length(value)), '0')
    FROM (SELECT nextval(code_sequence)::text AS value) AS sequence_value;
$$;

ALTER TABLE users ALTER COLUMN code SET DEFAULT next_prefixed_code('USR', 'users_code_seq');
ALTER TABLE refresh_tokens ALTER COLUMN code SET DEFAULT next_prefixed_code('RTK', 'refresh_tokens_code_seq');
ALTER TABLE cities ALTER COLUMN code SET DEFAULT next_prefixed_code('CTY', 'cities_code_seq');
ALTER TABLE branches ALTER COLUMN code SET DEFAULT next_prefixed_code('BRN', 'branches_code_seq');
ALTER TABLE user_branches ALTER COLUMN code SET DEFAULT next_prefixed_code('UBR', 'user_branches_code_seq');

DO $$
DECLARE
    account_code TEXT;
    candidate TEXT;
    suffix TEXT;
    attempt INTEGER := 0;
BEGIN
    SELECT code INTO account_code FROM users WHERE username = 'system';
    IF FOUND THEN
        suffix := right(lower(account_code), 16);
        candidate := 'system-' || suffix;
        WHILE EXISTS (SELECT FROM users WHERE username = candidate) LOOP
            attempt := attempt + 1;
            candidate := left('system-' || suffix, 29 - length(attempt::text)) || '-' || attempt;
        END LOOP;
        UPDATE users SET username = candidate, updated_by = 'system', updated_at = now()
        WHERE code = account_code;
    END IF;
END;
$$;

ALTER TABLE users ADD CONSTRAINT users_username_not_system CHECK (username <> 'system');

COMMIT;
