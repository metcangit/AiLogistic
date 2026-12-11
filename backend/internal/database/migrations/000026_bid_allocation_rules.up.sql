BEGIN;

DO $allocation_rules$
BEGIN
    -- The local development database may already have the draft allocation migration.
    IF to_regclass('bid_allocation_rules') IS NOT NULL
        AND to_regclass('booking_bid_allocations') IS NOT NULL
        AND EXISTS (
            SELECT 1 FROM information_schema.columns
            WHERE table_schema = current_schema()
              AND table_name = 'booking_requests' AND column_name = 'allocation_rule_code'
        )
    THEN
        RETURN;
    END IF;

    CREATE SEQUENCE bid_allocation_rules_code_seq;
    CREATE TABLE bid_allocation_rules (
        id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
        code TEXT NOT NULL UNIQUE DEFAULT next_prefixed_code('BAR', 'bid_allocation_rules_code_seq'),
        name TEXT,
        strategy TEXT CHECK (strategy IN ('MANUAL', 'FIRST_ACCEPT', 'LOWEST_RATE')),
        min_accepted_bids INTEGER DEFAULT 1 CHECK (min_accepted_bids > 0),
        rate_ceiling_percent NUMERIC(7,2) CHECK (rate_ceiling_percent > 0),
        require_remarks_on_override BOOLEAN DEFAULT false,
        fallback_to_next_ranked BOOLEAN DEFAULT false,
        vehicle_type_code TEXT,
        origin_branch_code TEXT,
        destination_branch_code TEXT,
        customer_code TEXT,
        priority INTEGER DEFAULT 1 CHECK (priority > 0),
        is_default BOOLEAN DEFAULT false,
        is_active BOOLEAN DEFAULT true,
        created_by TEXT,
        updated_by TEXT,
        created_at TIMESTAMPTZ DEFAULT now(),
        updated_at TIMESTAMPTZ DEFAULT now(),
        CHECK (code ~ '^BAR-[0-9]{6,}$'),
        CHECK (is_default IS NOT TRUE OR (vehicle_type_code IS NULL AND origin_branch_code IS NULL
            AND destination_branch_code IS NULL AND customer_code IS NULL))
    );
    CREATE UNIQUE INDEX bid_allocation_rules_name_key ON bid_allocation_rules (lower(name));
    CREATE UNIQUE INDEX bid_allocation_rules_active_default_key ON bid_allocation_rules (is_default)
        WHERE is_default IS TRUE AND is_active IS TRUE;
    CREATE INDEX bid_allocation_rules_vehicle_type_idx ON bid_allocation_rules (vehicle_type_code);
    CREATE INDEX bid_allocation_rules_origin_branch_idx ON bid_allocation_rules (origin_branch_code);
    CREATE INDEX bid_allocation_rules_destination_branch_idx ON bid_allocation_rules (destination_branch_code);
    CREATE INDEX bid_allocation_rules_customer_idx ON bid_allocation_rules (customer_code);
    CREATE TRIGGER bid_allocation_rules_code_immutable BEFORE UPDATE ON bid_allocation_rules
        FOR EACH ROW EXECUTE FUNCTION reject_code_change();

    -- The three seeded codes also map older booking approval modes to rules.
    INSERT INTO bid_allocation_rules (name, strategy, is_default, created_by, updated_by) VALUES
        ('Manual approval', 'MANUAL', true, 'system', 'system'),
        ('First accepted offer', 'FIRST_ACCEPT', false, 'system', 'system'),
        ('Lowest rate', 'LOWEST_RATE', false, 'system', 'system');

    ALTER TABLE booking_requests ADD COLUMN allocation_rule_code TEXT;
    CREATE INDEX booking_requests_allocation_rule_idx ON booking_requests (allocation_rule_code);
    UPDATE booking_requests SET allocation_rule_code = CASE approval_mode
        WHEN 'AUTO_FIRST_ACCEPT' THEN 'BAR-000002'
        WHEN 'AUTO_LOWEST_RATE' THEN 'BAR-000003'
        ELSE 'BAR-000001' END;

    CREATE SEQUENCE booking_bid_allocations_code_seq;
    CREATE TABLE booking_bid_allocations (
        id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
        code TEXT NOT NULL UNIQUE DEFAULT next_prefixed_code('BBA', 'booking_bid_allocations_code_seq'),
        booking_request_code TEXT,
        booking_bid_code TEXT,
        allocation_rule_code TEXT,
        allocation_type TEXT CHECK (allocation_type IN ('AUTO', 'MANUAL', 'FALLBACK')),
        rank_at_award INTEGER CHECK (rank_at_award > 0),
        rate NUMERIC(12,2) CHECK (rate >= 0),
        base_rate NUMERIC(12,2) CHECK (base_rate >= 0),
        is_override BOOLEAN DEFAULT false,
        remarks TEXT,
        allocated_by TEXT,
        allocated_at TIMESTAMPTZ DEFAULT now(),
        status TEXT DEFAULT 'ACTIVE' CHECK (status IN ('ACTIVE', 'SUPERSEDED')),
        created_by TEXT,
        updated_by TEXT,
        created_at TIMESTAMPTZ DEFAULT now(),
        updated_at TIMESTAMPTZ DEFAULT now(),
        CHECK (code ~ '^BBA-[0-9]{6,}$')
    );
    CREATE UNIQUE INDEX booking_bid_allocations_active_request_key ON booking_bid_allocations (booking_request_code)
        WHERE status = 'ACTIVE';
    CREATE INDEX booking_bid_allocations_request_idx ON booking_bid_allocations (booking_request_code);
    CREATE INDEX booking_bid_allocations_bid_idx ON booking_bid_allocations (booking_bid_code);
    CREATE INDEX booking_bid_allocations_rule_idx ON booking_bid_allocations (allocation_rule_code);
    CREATE TRIGGER booking_bid_allocations_code_immutable BEFORE UPDATE ON booking_bid_allocations
        FOR EACH ROW EXECUTE FUNCTION reject_code_change();

    -- Preserve the latest approved bid for existing assigned and confirmed bookings.
    INSERT INTO booking_bid_allocations (booking_request_code, booking_bid_code, allocation_rule_code, allocation_type,
        rank_at_award, rate, base_rate, is_override, allocated_by, allocated_at, created_by, updated_by)
    SELECT DISTINCT ON (q.code) q.code, b.code, q.allocation_rule_code,
        CASE WHEN b.approved_by = 'system' THEN 'AUTO' ELSE 'MANUAL' END,
        b.rank, COALESCE(b.rate, CASE WHEN q.bid_mode = 'ACCEPT_ONLY' THEN q.base_rate END), q.base_rate,
        COALESCE(b.approved_by <> 'system' AND b.rank > 1, false), COALESCE(b.approved_by, 'system'),
        COALESCE(b.approved_at, b.updated_at, q.updated_at, now()), 'system', 'system'
    FROM booking_requests q
    JOIN booking_bids b ON b.booking_request_code = q.code
    WHERE q.status_code IN (status_code_of('BR_VEHICLE_INFO_PENDING'), status_code_of('BR_CONFIRMED'))
      AND b.status_code IN (status_code_of('BB_APPROVED'), status_code_of('BB_CONFIRMED'))
    ORDER BY q.code, b.approved_at DESC NULLS LAST, b.code;
END;
$allocation_rules$;

COMMIT;
