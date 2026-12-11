package bookings

import (
	"context"
	"testing"
)

// TestRateCapShownToVendor: a rule with a rate ceiling gives the request a maxRate (base × ceiling %, rounded down to
// the paisa) that the vendor sees on its offer; a rate above it is refused, a rate at it is accepted.
func TestRateCapShownToVendor(t *testing.T) {
	f := newFixture(t, Config{})
	ctx := context.Background()
	var code string
	if err := f.pool.QueryRow(ctx, `INSERT INTO bid_allocation_rules (name, strategy, rate_ceiling_percent, customer_code, created_by, updated_by)
		VALUES ('Cap test '||gen_random_uuid(), 'MANUAL', 105.5, $1, 'test', 'test') RETURNING code`, f.customer).Scan(&code); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = f.pool.Exec(ctx, "DELETE FROM bid_allocation_rules WHERE code = $1", code) })

	r := f.create(ApprovalManual) // base rate 42000, so the cap is 44310.00
	b, err := f.svc.GetBid(f.vendor(0), f.bidFor(r, 0))
	if err != nil || b.Request == nil || b.Request.MaxRate == nil || !rateOf(b.Request.MaxRate).Equal(rateOf(rt("44310.00"))) {
		t.Fatalf("vendor must see maxRate 44310.00: %v %+v", err, b.Request)
	}
	_, err = f.accept(r, 0, 44310.01)
	wantCode(t, err, "RATE_ABOVE_CEILING")
	if _, err := f.accept(r, 0, 44310); err != nil {
		t.Fatal("a rate at the cap must be accepted:", err)
	}
	if other := f.reload(f.create(ApprovalManual).Code); other.MaxRate != nil && other.AllocationRuleCode != nil && *other.AllocationRuleCode != code {
		t.Fatalf("a request under a rule without a ceiling has no maxRate, got %v", other.MaxRate)
	}
}
