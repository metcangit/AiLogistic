BEGIN;

-- More allocation criteria an admin can add on the Carrier priorities page (none are added by default):
--   CAPACITY_ON_DATE  only carriers with a free vehicle of the type on the pickup day (Vehicle capacity page)
--   NEAREST_FIRST     within a priority, the carrier based nearest the pickup branch is asked first
--   FAIR_ROTATION     within a priority, the carrier with the fewest recent offers on the lane is asked first
--   ACCEPT_RATE       within a priority, the carrier that accepts most of its offers is asked first
-- While any of the last three is on, a priority's carriers are asked one at a time, in that order.
ALTER TABLE bid_allocation_criteria DROP CONSTRAINT bid_allocation_criteria_type_check;
ALTER TABLE bid_allocation_criteria ADD CONSTRAINT bid_allocation_criteria_type_check CHECK (criteria_type IS NULL OR criteria_type IN
    ('LANE_MATCH', 'PRIORITY_ORDER', 'CAPACITY_ON_DATE', 'NEAREST_FIRST', 'FAIR_ROTATION', 'ACCEPT_RATE'));

COMMIT;
