BEGIN;

DROP INDEX IF EXISTS vehicle_capacities_dates_idx;
ALTER TABLE vehicle_capacities DROP COLUMN is_active;

COMMIT;
