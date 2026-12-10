BEGIN;

-- vehicle_capacities (carrier, vehicle type, count, from and to date) was created by 000010 but never used.
-- The vehiclecapacities module now owns it; deleting an entry switches it off instead of removing the row.
ALTER TABLE vehicle_capacities ADD COLUMN is_active BOOLEAN DEFAULT true;
CREATE INDEX vehicle_capacities_dates_idx ON vehicle_capacities (from_date, to_date);

COMMIT;
