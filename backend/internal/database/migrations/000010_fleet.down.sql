BEGIN;
DROP TABLE IF EXISTS vehicle_capacities, drivers, vehicles, carriers, vehicle_types;
DROP SEQUENCE IF EXISTS vehicle_capacities_code_seq, drivers_code_seq, vehicles_code_seq, carriers_code_seq, vehicle_types_code_seq;
COMMIT;
