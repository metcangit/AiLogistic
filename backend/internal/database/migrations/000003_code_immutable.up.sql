BEGIN;

CREATE FUNCTION reject_code_change() RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
    IF NEW.code <> OLD.code THEN
        RAISE EXCEPTION 'code cannot be changed' USING ERRCODE = '23514';
    END IF;
    RETURN NEW;
END;
$$;

CREATE TRIGGER users_code_immutable
    BEFORE UPDATE ON users
    FOR EACH ROW EXECUTE FUNCTION reject_code_change();

CREATE TRIGGER refresh_tokens_code_immutable
    BEFORE UPDATE ON refresh_tokens
    FOR EACH ROW EXECUTE FUNCTION reject_code_change();

COMMIT;
