BEGIN;

-- Where a branch is, for maps and distance. Both are set or both are empty.
ALTER TABLE branches
    ADD COLUMN latitude NUMERIC(9,6),
    ADD COLUMN longitude NUMERIC(9,6),
    ADD CONSTRAINT branches_latitude_range CHECK (latitude BETWEEN -90 AND 90),
    ADD CONSTRAINT branches_longitude_range CHECK (longitude BETWEEN -180 AND 180),
    ADD CONSTRAINT branches_coordinates_pair CHECK ((latitude IS NULL) = (longitude IS NULL));

COMMIT;
