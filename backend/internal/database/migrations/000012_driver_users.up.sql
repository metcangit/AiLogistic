BEGIN;

-- Drivers are users with role driver (CLAUDE.md). A driver's users.carrier_code says which carrier
-- it drives for; booking_bids.driver_code and helper_driver_code hold USR codes from now on.
-- Rows of the old drivers table are not carried over: they have no sign-in details to make accounts from.
DROP TABLE IF EXISTS drivers;
DROP SEQUENCE IF EXISTS drivers_code_seq;

COMMIT;
