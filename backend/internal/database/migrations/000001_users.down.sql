BEGIN;

DROP TABLE users;
DROP SEQUENCE users_code_seq;

-- pgcrypto may be shared with other database objects.

COMMIT;
