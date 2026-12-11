BEGIN;

DELETE FROM bid_allocation_criteria WHERE criteria_type IN ('CAPACITY_ON_DATE', 'NEAREST_FIRST', 'FAIR_ROTATION', 'ACCEPT_RATE');
ALTER TABLE bid_allocation_criteria DROP CONSTRAINT bid_allocation_criteria_type_check;
ALTER TABLE bid_allocation_criteria ADD CONSTRAINT bid_allocation_criteria_type_check CHECK (criteria_type IS NULL OR criteria_type IN ('LANE_MATCH', 'PRIORITY_ORDER'));

COMMIT;
