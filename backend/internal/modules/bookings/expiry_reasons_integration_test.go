package bookings

import (
	"context"
	"testing"
)

// TestExpiryReasons: every way a request or offer closes without a booking records why, the history line says it,
// and a switched-off reason is not recorded.
func TestExpiryReasons(t *testing.T) {
	f := newFixture(t, Config{})
	ctx := context.Background()
	reasonOf := func(r BookingRequest) string { return deref(f.reload(r.Code).ExpiryReasonCode) }
	historyHas := func(r BookingRequest, text string) bool {
		var n int
		if err := f.pool.QueryRow(ctx, "SELECT count(*) FROM booking_histories WHERE booking_request_code = $1 AND description LIKE '%' || $2 || '%'", r.Code, text).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n > 0
	}

	// Request deadline passes with nobody accepted.
	late := f.create(ApprovalManual)
	if _, err := f.pool.Exec(ctx, "UPDATE booking_requests SET expiry_datetime = now() - interval '1 minute' WHERE code = $1", late.Code); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Expire(ctx); err != nil {
		t.Fatal(err)
	}
	got := f.reload(late.Code)
	if deref(got.ExpiryReasonCode) != ReasonDeadlinePassed || deref(got.ExpiryReasonName) != "Deadline passed" {
		t.Fatalf("deadline: want DEADLINE_PASSED, got %q %q", deref(got.ExpiryReasonCode), deref(got.ExpiryReasonName))
	}
	for _, b := range got.Bids {
		if deref(b.ExpiryReasonCode) != ReasonDeadlinePassed {
			t.Fatalf("bid %s: want DEADLINE_PASSED, got %q", b.Code, deref(b.ExpiryReasonCode))
		}
	}
	if !historyHas(late, "Reason: Deadline passed.") {
		t.Fatal("history must name the reason")
	}

	// Every carrier declines: no vendor accepted.
	declined := f.create(ApprovalManual)
	for v := range declined.Bids {
		if _, err := f.svc.Accept(f.vendor(v), f.bidFor(declined, v), StatusInput{Status: "REJECTED"}); err != nil {
			t.Fatal(err)
		}
	}
	if code := reasonOf(declined); code != ReasonNoVendorAccepted {
		t.Fatalf("all declined: want NO_VENDOR_ACCEPTED, got %q", code)
	}

	// Cancelled by the dispatcher.
	cancelled, err := f.svc.Cancel(f.dispatch(), f.create(ApprovalManual).Code, "")
	if err != nil {
		t.Fatal(err)
	}
	if deref(cancelled.ExpiryReasonCode) != ReasonRequestCancelled || deref(cancelled.Bids[0].ExpiryReasonCode) != ReasonRequestCancelled {
		t.Fatalf("cancel: want REQUEST_CANCELLED, got %q", deref(cancelled.ExpiryReasonCode))
	}

	// Cancelled after the vehicle details ran late.
	overdue := f.create(ApprovalManual)
	if _, err := f.accept(overdue, 0, 40000); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Approve(f.dispatch(), f.bidFor(overdue, 0), ""); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, "UPDATE booking_requests SET vehicle_info_due_at = now() - interval '1 minute' WHERE code = $1", overdue.Code); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Cancel(f.dispatch(), overdue.Code, ""); err != nil {
		t.Fatal(err)
	}
	if code := reasonOf(overdue); code != ReasonVehicleDetailsMiss {
		t.Fatalf("overdue vehicle details: want VEHICLE_DETAILS_NOT_SUBMITTED, got %q", code)
	}

	// Reword a reason, then switch it off: it is no longer recorded.
	off := false
	name := "Called off"
	x, err := f.svc.UpdateExpiryReason(f.dispatch(), ReasonRequestCancelled, ExpiryReasonInput{Name: &name})
	if err != nil || deref(x.Name) != "Called off" {
		t.Fatalf("rename: %v %+v", err, x)
	}
	renamed, err := f.svc.Cancel(f.dispatch(), f.create(ApprovalManual).Code, "")
	if err != nil || deref(renamed.ExpiryReasonName) != "Called off" || !historyHas(renamed, "Reason: Called off.") {
		t.Fatalf("renamed reason must show the new name: %v %q", err, deref(renamed.ExpiryReasonName))
	}
	if _, err := f.svc.UpdateExpiryReason(f.dispatch(), ReasonRequestCancelled, ExpiryReasonInput{IsActive: &off}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		on, orig := true, "Request cancelled"
		_, _ = f.svc.UpdateExpiryReason(f.dispatch(), ReasonRequestCancelled, ExpiryReasonInput{Name: &orig, IsActive: &on})
	})
	quiet, err := f.svc.Cancel(f.dispatch(), f.create(ApprovalManual).Code, "")
	if err != nil || quiet.ExpiryReasonCode != nil || historyHas(quiet, "Reason:") {
		t.Fatalf("switched-off reason must not be recorded: %v %q", err, deref(quiet.ExpiryReasonCode))
	}

	blank := " "
	_, err = f.svc.UpdateExpiryReason(f.dispatch(), ReasonRequestCancelled, ExpiryReasonInput{Name: &blank})
	wantCode(t, err, "VALIDATION_ERROR")
	_, err = f.svc.UpdateExpiryReason(f.dispatch(), "NOPE", ExpiryReasonInput{IsActive: &off})
	if err == nil {
		t.Fatal("unknown reason must fail")
	}
	list, err := f.svc.ListExpiryReasons(ctx)
	if err != nil || len(list) < 5 {
		t.Fatalf("list: %v %d", err, len(list))
	}
}
