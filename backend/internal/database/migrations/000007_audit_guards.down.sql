BEGIN;

ALTER TABLE users DROP CONSTRAINT users_username_not_system;

ALTER TABLE users ALTER COLUMN code SET DEFAULT ('USR-' || lpad(nextval('users_code_seq')::text, 6, '0'));
ALTER TABLE refresh_tokens ALTER COLUMN code SET DEFAULT ('RTK-' || lpad(nextval('refresh_tokens_code_seq')::text, 6, '0'));
ALTER TABLE cities ALTER COLUMN code SET DEFAULT ('CTY-' || lpad(nextval('cities_code_seq')::text, 6, '0'));
ALTER TABLE branches ALTER COLUMN code SET DEFAULT ('BRN-' || lpad(nextval('branches_code_seq')::text, 6, '0'));
ALTER TABLE user_branches ALTER COLUMN code SET DEFAULT ('UBR-' || lpad(nextval('user_branches_code_seq')::text, 6, '0'));

DROP FUNCTION next_prefixed_code(TEXT, REGCLASS);

COMMIT;
