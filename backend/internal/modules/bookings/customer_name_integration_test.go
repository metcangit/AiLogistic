package bookings

import (
	"strings"
	"testing"
	"time"
)

// TestTypedCustomerAndInstructions: a request can name a customer without an account and carry special
// instructions; carriers see the instructions but not the customer.
func TestTypedCustomerAndInstructions(t *testing.T) {
	f := newFixture(t, Config{})
	base := CreateRequestInput{OriginBranchCode: f.origin, DestinationBranchCode: f.dest, VehicleTypeCode: f.truck,
		BaseRate: rt("40000"), AppointmentTime: time.Now().Add(24 * time.Hour), DeliveryTime: time.Now().Add(30 * time.Hour)}

	_, err := f.svc.CreateRequest(f.dispatch(), base)
	wantCode(t, err, "VALIDATION_ERROR") // no customer at all
	long := base
	long.CustomerName, long.SpecialInstructions = "Walk-in", strings.Repeat("x", 1001)
	_, err = f.svc.CreateRequest(f.dispatch(), long)
	wantCode(t, err, "VALIDATION_ERROR")

	in := base
	in.CustomerName, in.SpecialInstructions = "  Shree   Ganesh Traders ", " Call Mr. Rao 30 min before pickup. Fragile. "
	r, err := f.svc.CreateRequest(f.dispatch(), in)
	if err != nil {
		t.Fatal(err)
	}
	if r.CustomerCode != nil || deref(r.CustomerName) != "Shree Ganesh Traders" || deref(r.SpecialInstructions) != "Call Mr. Rao 30 min before pickup. Fragile." {
		t.Fatalf("typed customer and instructions: %+v", r)
	}
	bid, err := f.svc.GetBid(f.vendor(0), f.bidFor(r, 0))
	if err != nil || bid.Request == nil || deref(bid.Request.SpecialInstructions) == "" || bid.Request.CustomerName != nil {
		t.Fatalf("carrier sees instructions, not the customer: %+v %v", bid.Request, err)
	}

	// A customer account still works, and its name wins.
	acct := base
	acct.CustomerCode = f.customer
	if r, err = f.svc.CreateRequest(f.dispatch(), acct); err != nil || deref(r.CustomerCode) != f.customer || deref(r.CustomerName) != "Customer" {
		t.Fatalf("customer account: %+v %v", r, err)
	}
}
