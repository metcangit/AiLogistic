BEGIN;

DROP TRIGGER refresh_tokens_code_immutable ON refresh_tokens;
DROP TRIGGER users_code_immutable ON users;
DROP FUNCTION reject_code_change();

COMMIT;
