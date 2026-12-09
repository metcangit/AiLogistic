BEGIN;

DROP TRIGGER user_branches_code_immutable ON user_branches;
DROP TABLE user_branches;
DROP SEQUENCE user_branches_code_seq;

COMMIT;
