BEGIN;

-- The original role constraint cannot represent vendors. Rollback fails if any remain.
ALTER TABLE users DROP CONSTRAINT users_role_valid;
ALTER TABLE users ADD CONSTRAINT users_role_valid
    CHECK (role IN ('admin', 'manager', 'dispatcher', 'driver', 'customer'));
ALTER TABLE users DROP COLUMN carrier_code;
ALTER TABLE branches DROP COLUMN address_code;

DROP TRIGGER addresses_code_immutable ON addresses;
DROP TABLE addresses;
DROP SEQUENCE addresses_code_seq;

COMMIT;
