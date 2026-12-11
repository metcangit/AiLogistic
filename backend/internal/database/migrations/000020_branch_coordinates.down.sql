BEGIN;

ALTER TABLE branches
    DROP CONSTRAINT IF EXISTS branches_coordinates_pair,
    DROP CONSTRAINT IF EXISTS branches_longitude_range,
    DROP CONSTRAINT IF EXISTS branches_latitude_range,
    DROP COLUMN IF EXISTS longitude,
    DROP COLUMN IF EXISTS latitude;

COMMIT;
