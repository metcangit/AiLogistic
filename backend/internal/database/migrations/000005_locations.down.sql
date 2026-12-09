BEGIN;

DROP TRIGGER branches_code_immutable ON branches;
DROP TRIGGER cities_code_immutable ON cities;
DROP TABLE branches;
DROP TABLE cities;
DROP SEQUENCE branches_code_seq;
DROP SEQUENCE cities_code_seq;

COMMIT;
