BEGIN;
DROP TABLE booking_bid_allocations;
DROP SEQUENCE booking_bid_allocations_code_seq;
ALTER TABLE booking_requests DROP COLUMN allocation_rule_code;
DROP TABLE bid_allocation_rules;
DROP SEQUENCE bid_allocation_rules_code_seq;
COMMIT;
