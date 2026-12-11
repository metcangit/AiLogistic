BEGIN;

-- A request's customer can be typed in (customer_name) instead of picked from the customer accounts
-- (customer_code), and a request can carry special instructions for the carrier.
ALTER TABLE booking_requests
    ADD COLUMN customer_name TEXT CHECK (char_length(customer_name) BETWEEN 1 AND 120),
    ADD COLUMN special_instructions TEXT CHECK (char_length(special_instructions) BETWEEN 1 AND 1000);

COMMIT;
