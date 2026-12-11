package bookings

import (
	"context"
	"testing"
	"time"

	"logistics/internal/modules/bidpriorities"
)

// TestSameBranchTrip: origin and destination may be the same branch, for requests and carrier priorities.
func TestSameBranchTrip(t *testing.T) {
	f := newFixture(t, Config{})
	alloc := bidpriorities.NewService(bidpriorities.NewRepository(f.pool))
	_, err := alloc.CreatePriority(context.Background(), bidpriorities.PriorityInput{OriginBranchCode: f.origin, DestinationBranchCode: f.origin,
		VehicleTypeCode: f.truck, CarrierCode: f.carriers[1], Priority: 1})
	if err != nil {
		t.Fatalf("same-branch lane: %v", err)
	}
	r, err := f.svc.CreateRequest(f.dispatch(), CreateRequestInput{OriginBranchCode: f.origin, DestinationBranchCode: f.origin,
		CustomerCode: f.customer, VehicleTypeCode: f.truck, BaseRate: rt("9000"),
		AppointmentTime: time.Now().Add(24 * time.Hour), DeliveryTime: time.Now().Add(26 * time.Hour)})
	if err != nil {
		t.Fatalf("same-branch request: %v", err)
	}
	if len(r.Bids) != 1 || deref(r.Bids[0].VendorCode) != f.carriers[1] {
		t.Fatalf("the same-branch lane's priority carrier gets the offer: %+v", r.Bids)
	}
}
