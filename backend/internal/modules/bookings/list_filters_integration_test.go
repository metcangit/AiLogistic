package bookings

import (
	"testing"
	"time"
)

// TestListFilters: the board filters by branch, vehicle type, booking type, customer and pickup day.
func TestListFilters(t *testing.T) {
	f := newFixture(t, Config{})
	ctx := f.dispatch()
	cfg, err := f.svc.SaveBookingType(ctx, "", BookingTypeInput{Name: "Filter " + f.tag, AllowVendorBidding: ptr(true)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = f.pool.Exec(t.Context(), "DELETE FROM booking_types WHERE code = $1", cfg.Code) })
	ist := time.FixedZone("IST", 5*3600+1800)
	day := func(d int) time.Time { // 10:00 India time, d days from tomorrow
		y, m, dd := time.Now().In(ist).Date()
		return time.Date(y, m, dd+1+d, 10, 0, 0, 0, ist)
	}
	mk := func(customer, bookingType string, pickup time.Time) string {
		r, err := f.svc.CreateRequest(ctx, CreateRequestInput{BookingTypeCode: bookingType, OriginBranchCode: f.origin, DestinationBranchCode: f.dest,
			CustomerName: customer, VehicleTypeCode: f.truck, BaseRate: rt("40000"), AppointmentTime: pickup, DeliveryTime: pickup.Add(6 * time.Hour)})
		if err != nil {
			t.Fatal(err)
		}
		return r.Code
	}
	a := mk("Alpha Traders "+f.tag, cfg.Code, day(0))
	b := mk("Beta_Mills "+f.tag, "", day(2))
	codes := func(lf ListFilter) []string {
		t.Helper()
		lf.OriginBranchCode = f.origin // only this test's requests
		list, _, err := f.svc.ListRequests(ctx, lf)
		if err != nil {
			t.Fatal(err)
		}
		out := []string{}
		for _, r := range list {
			out = append(out, r.Code)
		}
		return out
	}
	same := func(name string, got []string, want ...string) {
		t.Helper()
		if len(got) != len(want) {
			t.Fatalf("%s: got %v want %v", name, got, want)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("%s: got %v want %v", name, got, want)
			}
		}
	}
	same("all", codes(ListFilter{}), b, a)
	same("booking type", codes(ListFilter{BookingTypeCode: cfg.Code}), a)
	same("system defaults", codes(ListFilter{BookingTypeCode: "NONE"}), b)
	same("customer", codes(ListFilter{Customer: "beta_"}), b)
	same("customer with a % sign", codes(ListFilter{Customer: "%"}))
	same("search finds the customer", codes(ListFilter{Q: "alpha traders"}), a)
	d0 := day(0).Format("2006-01-02")
	same("pickup from", codes(ListFilter{PickupFrom: day(1).Format("2006-01-02")}), b)
	same("pickup to", codes(ListFilter{PickupTo: d0}), a)
	same("one day", codes(ListFilter{PickupFrom: d0, PickupTo: d0}), a)
	same("destination", codes(ListFilter{DestinationBranchCode: f.origin}))
	for _, bad := range []ListFilter{{PickupFrom: "15/12/2026"}, {OriginBranchCode: "x"}, {BookingTypeCode: "BTY"},
		{PickupFrom: "2026-12-20", PickupTo: "2026-12-10"}} {
		if _, _, err := f.svc.ListRequests(ctx, bad); err == nil {
			t.Fatalf("bad filter accepted: %+v", bad)
		}
	}
}
