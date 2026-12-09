BEGIN;
-- Vendor accounts must be removed or given another role before rolling back.
ALTER TABLE users DROP CONSTRAINT users_role_valid;
ALTER TABLE users ADD CONSTRAINT users_role_valid CHECK (role IN ('admin', 'manager', 'dispatcher', 'driver', 'customer'));
DROP TABLE IF EXISTS vehicle_capacities, drivers, vehicles, carrier_users, carriers, vehicle_types;
DROP SEQUENCE IF EXISTS vehicle_capacities_code_seq, drivers_code_seq, vehicles_code_seq, carrier_users_code_seq, carriers_code_seq, vehicle_types_code_seq;
COMMIT;
