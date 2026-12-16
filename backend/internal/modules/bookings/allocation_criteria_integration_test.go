package bookings

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"logistics/internal/modules/bidpriorities"
)

// TestAllocationCriteria: the criteria an admin can add change who gets the offer, and the history says why.
func TestAllocationCriteria(t *testing.T) {
	f := newFixture(t, Config{})
	ctx := context.Background()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := f.pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	alloc := bidpriorities.NewService(bidpriorities.NewRepository(f.pool))
	var added []string
	add := func(criteriaType string) string {
		t.Helper()
		c, err := alloc.AddCriteria(ctx, criteriaType)
		if err != nil {
			t.Fatal(err)
		}
		added = append(added, c.Code)
		return c.Code
	}
	remove := func(code string) {
		t.Helper()
		if err := alloc.RemoveCriteria(ctx, code); err != nil {
			t.Fatal(err)
		}
	}
	var homes []string
	t.Cleanup(func() {
		for _, c := range added {
			_ = alloc.RemoveCriteria(context.Background(), c)
		}
		_, _ = f.pool.Exec(context.Background(), "DELETE FROM vehicle_capacities WHERE carrier_code = ANY($1)", f.carriers)
		_, _ = f.pool.Exec(context.Background(), "UPDATE users SET branch_code = NULL WHERE code = ANY($1)", f.vendors)
		_, _ = f.pool.Exec(context.Background(), "DELETE FROM branches WHERE code = ANY($1)", homes)
	})

	// The three truck carriers share priority 1 on the lane.
	for i := 0; i < 3; i++ {
		exec(`INSERT INTO bid_priorities (origin_branch_code, destination_branch_code, vehicle_type_code, carrier_code, priority)
			VALUES ($1, $2, $3, $4, 1)`, f.origin, f.dest, f.truck, f.carriers[i])
	}
	// Pickup branch in Mumbai; carrier 0 is based in Delhi, carrier 1 in Pune, carrier 2 has no location.
	exec("UPDATE branches SET latitude = 19.1136, longitude = 72.8697 WHERE code = $1", f.origin)
	for i, ll := range [][2]float64{{28.5319, 77.2713}, {18.5204, 73.8567}} {
		var b string
		if err := f.pool.QueryRow(ctx, `INSERT INTO branches (name, city_code, latitude, longitude)
			SELECT $1, city_code, $2, $3 FROM branches WHERE code = $4 RETURNING code`, "Home "+f.tag+string(rune('A'+i)), ll[0], ll[1], f.origin).Scan(&b); err != nil {
			t.Fatal(err)
		}
		homes = append(homes, b)
		exec("UPDATE users SET branch_code = $1 WHERE code = $2", b, f.vendors[i])
	}

	// Built-in criteria cannot be removed, and the catalog has no unknown types.
	list, _ := alloc.ListCriteria(ctx)
	for _, c := range list {
		if deref(c.CriteriaType) == bidpriorities.CriteriaLaneMatch {
			if c.Removable || alloc.RemoveCriteria(ctx, c.Code) == nil {
				t.Fatal("lane match must not be removable")
			}
		}
	}
	if _, err := alloc.AddCriteria(ctx, "CHEAPEST"); err == nil {
		t.Fatal("unknown criteria type added")
	}

	// Nearest first: one carrier at a time, nearest first, unknown location last.
	nearest := add(bidpriorities.CriteriaNearestFirst)
	if _, err := alloc.AddCriteria(ctx, bidpriorities.CriteriaNearestFirst); err == nil {
		t.Fatal("the same criteria twice")
	}
	r := f.create(ApprovalManual)
	if len(r.Bids) != 1 || deref(r.Bids[0].VendorCode) != f.carriers[1] {
		t.Fatalf("nearest carrier should be asked alone first: %+v", r.Bids)
	}
	if !historyHas(r, "(priority 1 · nearest, ") {
		t.Fatalf("history should say why: %+v", r.History)
	}
	if n := createdVendorNames(r); len(n) != 1 {
		t.Fatalf("creation entry should still list the vendor: %v", n)
	}
	if _, err := f.svc.Decline(f.vendor(1), f.bidFor(r, 1), StatusInput{Status: "REJECTED"}); err != nil {
		t.Fatal(err)
	}
	r = f.reload(r.Code)
	if len(r.Bids) != 2 || f.bidFor(r, 0) == "" || !historyHas(r, "next carrier at priority 1") {
		t.Fatalf("after a decline the next nearest carrier is asked: %+v", r.Bids)
	}
	if res, err := f.svc.Rebroadcast(f.dispatch(), r.Code); err != nil || res.AddedBidCount != 0 {
		t.Fatalf("rebroadcast must wait while the current carrier can answer: %+v %v", res, err)
	}
	remove(nearest)

	// Free vehicle on the pickup day: only carrier 2 has one; the others are skipped with a reason.
	capacity := add(bidpriorities.CriteriaCapacityOnDate)
	day := time.Now().In(time.FixedZone("IST", 5*3600+1800)).Add(24 * time.Hour).Format("2006-01-02")
	exec(`INSERT INTO vehicle_capacities (vehicle_type_code, carrier_code, count, from_date, to_date) VALUES ($1, $2, 1, $3, $3)`, f.truck, f.carriers[2], day)
	r = f.create(ApprovalManual)
	if len(r.Bids) != 1 || deref(r.Bids[0].VendorCode) != f.carriers[2] || !historyHas(r, "skipped: no free Truck") || !historyHas(r, "1 free Truck") {
		t.Fatalf("only the carrier with a free vehicle should be asked: %+v %+v", r.Bids, r.History)
	}
	exec("DELETE FROM vehicle_capacities WHERE carrier_code = ANY($1)", f.carriers)
	_, err := f.svc.CreateRequest(f.dispatch(), CreateRequestInput{
		OriginBranchCode: f.origin, DestinationBranchCode: f.dest, CustomerCode: f.customer, VehicleTypeCode: f.truck,
		BaseRate: rt("40000"), AppointmentTime: time.Now().Add(24 * time.Hour), DeliveryTime: time.Now().Add(30 * time.Hour)})
	if e, ok := err.(*Error); !ok || e.Code != "NO_ELIGIBLE_VENDOR" || !strings.Contains(e.Message, "free vehicle") {
		t.Fatalf("no free vehicle anywhere: %v", err)
	}
	remove(capacity)

	// Take turns: two requests in a row go to different carriers first.
	add(bidpriorities.CriteriaFairRotation)
	a := f.create(ApprovalManual)
	b := f.create(ApprovalManual)
	if len(a.Bids) != 1 || len(b.Bids) != 1 || deref(a.Bids[0].VendorCode) == deref(b.Bids[0].VendorCode) {
		t.Fatalf("rotation should change who goes first: %+v / %+v", a.Bids, b.Bids)
	}
}

func historyHas(r BookingRequest, part string) bool {
	for _, h := range r.History {
		if strings.Contains(deref(h.Text), part) {
			return true
		}
	}
	return false
}

func createdVendorNames(r BookingRequest) []string {
	for _, h := range r.History {
		if strings.HasPrefix(deref(h.Text), requestCreatedPrefix) {
			return h.VendorNames
		}
	}
	return nil
}

func TestBroadcastDefaultsAndCriteriaSwitches(t *testing.T) {
	f := newFixture(t, Config{})
	ctx := t.Context()
	allocator := bidpriorities.NewService(bidpriorities.NewRepository(f.pool))
	before, err := allocator.BroadcastSettings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if _, err := allocator.UpdateBroadcastSettings(cleanup, before); err != nil {
			t.Error(err)
		}
	})

	list, err := allocator.ListCriteria(ctx)
	if err != nil {
		t.Fatal(err)
	}
	codes := map[string]string{}
	for _, c := range list {
		codes[deref(c.CriteriaType)] = c.Code
	}
	toggle := func(kind string, enabled bool) {
		t.Helper()
		if _, err := allocator.UpdateCriteria(ctx, codes[kind], bidpriorities.CriteriaUpdate{IsActive: &enabled}); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		for _, kind := range []string{bidpriorities.CriteriaLaneMatch, bidpriorities.CriteriaPriorityOrder} {
			if _, err := allocator.UpdateCriteria(context.Background(), codes[kind], bidpriorities.CriteriaUpdate{IsActive: ptr(true)}); err != nil {
				t.Error(err)
			}
		}
	})
	for i := range 2 {
		if _, err := f.pool.Exec(ctx, `INSERT INTO bid_priorities (origin_branch_code, destination_branch_code,
			vehicle_type_code, carrier_code, priority) VALUES ($1, $2, $3, $4, $5)`, f.origin, f.dest, f.truck, f.carriers[i], i+1); err != nil {
			t.Fatal(err)
		}
	}

	if _, err := allocator.UpdateBroadcastSettings(ctx, bidpriorities.BroadcastSettings{Mode: bidpriorities.BroadcastByTier, TierWaitMinutes: ptr(11)}); err != nil {
		t.Fatal(err)
	}
	checkGroup := func(after int, want ...string) {
		t.Helper()
		group, ok, err := allocator.NextGroup(ctx, bidpriorities.Query{
			OriginBranchCode: f.origin, DestinationBranchCode: f.dest, VehicleTypeCode: f.truck,
			BroadcastMode: bidpriorities.BroadcastByTier, AfterPriority: after,
		})
		if err != nil || !ok || !slices.Equal(group.CarrierCodes, want) {
			t.Fatalf("after %d: got %+v, want %v, err %v", after, group, want, err)
		}
	}
	toggle(bidpriorities.CriteriaPriorityOrder, false)
	checkGroup(0, f.carriers[:3]...)
	// An older client using the lane code must toggle the same setting.
	toggle(bidpriorities.CriteriaLaneMatch, true)
	checkGroup(0, f.carriers[0])
	checkGroup(1, f.carriers[1])
	tiered := f.create(ApprovalManual)
	if deref(tiered.BidBroadcastMode) != string(bidpriorities.BroadcastByTier) || len(tiered.Bids) != 1 ||
		deref(tiered.Bids[0].VendorCode) != f.carriers[0] || intv(tiered.Bids[0].ExpiryInMin) != 11 {
		t.Fatalf("expected tier 1 with the saved wait time, got %+v", tiered)
	}
	if _, err := allocator.UpdateBroadcastSettings(ctx, bidpriorities.BroadcastSettings{Mode: bidpriorities.BroadcastAllAtOnce, TierWaitMinutes: ptr(22)}); err != nil {
		t.Fatal(err)
	}
	all := f.create(ApprovalManual)
	if deref(all.BidBroadcastMode) != string(bidpriorities.BroadcastAllAtOnce) || len(all.Bids) != 2 ||
		intv(all.Bids[0].ExpiryInMin) != 15 || intv(all.Bids[1].ExpiryInMin) != 15 {
		t.Fatalf("expected both configured carriers with the system time, got %+v", all)
	}
	if _, err := f.svc.Decline(f.vendor(0), f.bidFor(tiered, 0), StatusInput{}); err != nil {
		t.Fatal(err)
	}
	reloaded := f.reload(tiered.Code)
	if intv(reloaded.CurrentPriority) != 2 || intv(reloaded.BidExpiryInMin) != 11 || len(reloaded.Bids) != 2 {
		t.Fatalf("existing booking lost its tier or wait settings: %+v", reloaded)
	}
}
