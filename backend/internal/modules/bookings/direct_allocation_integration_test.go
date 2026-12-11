package bookings

import (
	"sync"
	"testing"
	"time"
)

func TestBookingTypeWithoutBiddingGoesToStaffAllocation(t *testing.T) {
	f := newFixture(t, Config{})
	ctx := f.dispatch()
	name := "Direct allocation " + f.tag
	typ, err := f.svc.SaveBookingType(ctx, "", BookingTypeInput{Name: name, SupportBidding: ptr(false), AllowVendorBidding: ptr(false)})
	if err != nil || typ.SupportBidding == nil || *typ.SupportBidding {
		t.Fatalf("save booking type with bidding off: %+v, %v", typ, err)
	}

	now := time.Now().UTC()
	input := CreateRequestInput{
		BookingTypeCode: typ.Code, OriginBranchCode: f.origin, DestinationBranchCode: f.dest,
		CustomerCode: f.customer, VehicleTypeCode: f.truck, BaseRate: rt("42000"),
		AppointmentTime: now.Add(24 * time.Hour), DeliveryTime: now.Add(30 * time.Hour),
	}
	ready, err := f.svc.CreateRequest(ctx, input)
	if err != nil || ready.SupportBidding == nil || *ready.SupportBidding ||
		deref(ready.StatusCode) != BRPendingAllocation || len(ready.Bids) != 0 || ready.ExpiryDatetime != nil {
		t.Fatalf("expected an allocation queue entry without offers or deadline: %+v, %v", ready, err)
	}
	summary, err := f.svc.Summary(ctx)
	if err != nil || summary[BRPendingAllocation] != 1 {
		t.Fatalf("expected one ready-for-allocation request: %v, %v", summary, err)
	}
	carriers, err := f.svc.DirectAllocationCarriers(ctx, ready.Code)
	if err != nil || len(carriers) != 3 {
		t.Fatalf("expected eligible carriers with trucks: %v, %v", carriers, err)
	}
	_, err = f.svc.AssignCarrier(ctx, ready.Code, AssignCarrierInput{CarrierCode: f.carriers[3]})
	wantCode(t, err, "CARRIER_NOT_ELIGIBLE")

	// Changing the booking type affects future requests, so this one still requires assignment.
	if _, err := f.svc.SaveBookingType(ctx, typ.Code, BookingTypeInput{Name: name, SupportBidding: ptr(true), AllowVendorBidding: ptr(false)}); err != nil {
		t.Fatal(err)
	}
	if pending := f.reload(ready.Code); deref(pending.StatusCode) != BRPendingAllocation || len(pending.Bids) != 0 {
		t.Fatalf("existing booking switched flow: %+v", pending)
	}

	var wg sync.WaitGroup
	outcomes := make(chan error, 2)
	for _, carrier := range f.carriers[:2] {
		wg.Go(func() {
			_, err := f.svc.AssignCarrier(ctx, ready.Code, AssignCarrierInput{CarrierCode: carrier})
			outcomes <- err
		})
	}
	wg.Wait()
	close(outcomes)
	successes := 0
	for err := range outcomes {
		if err == nil {
			successes++
		} else {
			wantCode(t, err, "INVALID_TRANSITION")
		}
	}
	if successes != 1 {
		t.Fatalf("expected one successful assignment, got %d", successes)
	}
	assigned := f.reload(ready.Code)
	if deref(assigned.StatusCode) != BRVehicleInfoPending || len(assigned.Bids) != 1 ||
		deref(assigned.Bids[0].StatusCode) != BBApproved || assigned.VehicleInfoDueAt == nil {
		t.Fatalf("expected one approved assignment needing details: %+v", assigned)
	}
	allocations, err := f.svc.ListAllocations(ctx, ready.Code)
	if err != nil || len(allocations) != 1 || deref(allocations[0].AllocationType) != allocationManual ||
		isTrue(allocations[0].IsOverride) || allocations[0].RankAtAward != nil || deref(allocations[0].Status) != "ACTIVE" {
		t.Fatalf("expected one unranked direct allocation: %+v, %v", allocations, err)
	}

	withOffers, err := f.svc.CreateRequest(ctx, input)
	if err != nil || !isTrue(withOffers.SupportBidding) || deref(withOffers.BidMode) != ModeAcceptOnly ||
		deref(withOffers.StatusCode) != BRPendingBID || len(withOffers.Bids) == 0 {
		t.Fatalf("expected the enabled type to send fixed-rate offers: %+v, %v", withOffers, err)
	}
}
