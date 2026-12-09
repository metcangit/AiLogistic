BEGIN;

DROP TRIGGER statuses_code_immutable ON statuses;
DROP TABLE statuses;
DROP SEQUENCE statuses_code_seq;

COMMIT;
