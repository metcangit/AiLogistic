package bookings

import (
	"sync"
	"testing"
	"time"
)

func TestSupportBiddingControlsVendorRate(t *testing.T) {
	f := newFixture(t, Config{})
	ctx := f.dispatch()
	now := time.Now().UTC()
	input := CreateRequestInput{
		SupportBidding: ptr(false), OriginBranchCode: f.origin, DestinationBranchCode: f.dest,
		CustomerCode: f.customer, VehicleTypeCode: f.truck, BaseRate: rt("42000"),
		AppointmentTime: now.Add(24 * time.Hour), DeliveryTime: now.Add(30 * time.Hour),
	}
	fixed, err := f.svc.CreateRequest(ctx, input)
	if err != nil || fixed.SupportBidding == nil || *fixed.SupportBidding ||
		deref(fixed.BidMode) != ModeAcceptOnly || deref(fixed.StatusCode) != BRPendingBID || fixed.ExpiryDatetime == nil {
		t.Fatalf("expected fixed-rate offers with a deadline: %+v, %v", fixed, err)
	}
	bid := f.bidFor(fixed, 0)
	_, err = f.svc.Accept(f.vendor(0), bid, StatusInput{Status: "ACCEPTED", Rate: rt("41000")})
	wantCode(t, err, "RATE_NOT_ALLOWED")
	declined := f.bidFor(fixed, 1)
	if _, err := f.svc.Decline(f.vendor(1), declined, StatusInput{}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Accept(f.vendor(0), bid, StatusInput{Status: "ACCEPTED"}); err != nil {
		t.Fatal(err)
	}
	reloaded := f.reload(fixed.Code)
	if bidStatus(reloaded, bid) != BBAccepted || bidStatus(reloaded, declined) != BBRejected {
		t.Fatalf("expected an acceptance and a rejection: %+v", reloaded.Bids)
	}

	typ, err := f.svc.SaveBookingType(ctx, "", BookingTypeInput{Name: "Fixed rate " + f.tag, SupportBidding: ptr(false)})
	if err != nil {
		t.Fatal(err)
	}
	input.BookingTypeCode, input.SupportBidding = typ.Code, nil
	fixedByType, err := f.svc.CreateRequest(ctx, input)
	if err != nil || deref(fixedByType.BidMode) != ModeAcceptOnly || len(fixedByType.Bids) == 0 {
		t.Fatalf("expected fixed-rate offers from the booking type: %+v, %v", fixedByType, err)
	}
	input.SupportBidding = ptr(true)
	competitive, err := f.svc.CreateRequest(ctx, input)
	if err != nil || !isTrue(competitive.SupportBidding) || deref(competitive.BidMode) != ModeAcceptWithRate {
		t.Fatalf("expected the request toggle to enable vendor rates: %+v, %v", competitive, err)
	}
	if _, err := f.svc.Accept(f.vendor(0), f.bidFor(competitive, 0), StatusInput{Status: "ACCEPTED", Rate: rt("41000")}); err != nil {
		t.Fatal(err)
	}
}

func TestLegacyDirectBookingCanBeAssignedOnce(t *testing.T) {
	f := newFixture(t, Config{})
	ctx := f.dispatch()
	now := time.Now().UTC()
	code, err := f.svc.repo.insertRequest(ctx, request{
		StatusCode: ptr(BRPendingAllocation), SupportBidding: ptr(false), AllocationRuleCode: ptr(seedManualRule),
		OriginBranchCode: &f.origin, DestinationBranchCode: &f.dest, CustomerCode: &f.customer, VehicleTypeCode: &f.truck,
		AppointmentTime: ptr(now.Add(24 * time.Hour)), DeliveryTime: ptr(now.Add(30 * time.Hour)),
		BaseRate: rt("42000"), VehicleDetailsRequired: ptr(true),
	}, "system")
	if err != nil {
		t.Fatal(err)
	}
	ready := f.reload(code)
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
}
