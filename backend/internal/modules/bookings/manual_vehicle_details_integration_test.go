package bookings

import (
	"context"
	"testing"
)

func TestManualVehicleDetails(t *testing.T) {
	f := newFixture(t, Config{})
	r := f.create(ApprovalManual)
	if _, err := f.accept(r, 0, 40000); err != nil {
		t.Fatal(err)
	}
	bid := f.bidFor(r, 0)
	if _, err := f.svc.Approve(f.dispatch(), bid, ""); err != nil {
		t.Fatal(err)
	}
	for name, in := range map[string]VehicleDetailsInput{
		"nothing":          {},
		"both vehicles":    {VehicleCode: f.vehicles[0][0], VehicleNumber: "HR 26 DK 1234", DriverCode: f.drivers[0][0]},
		"bad registration": {VehicleNumber: "x", DriverCode: f.drivers[0][0]},
		"name, no phone":   {VehicleCode: f.vehicles[0][0], DriverName: "Ravi Kumar"},
		"bad phone":        {VehicleCode: f.vehicles[0][0], DriverName: "Ravi Kumar", DriverPhone: "call me"},
		"both drivers":     {VehicleCode: f.vehicles[0][0], DriverCode: f.drivers[0][0], DriverName: "Ravi", DriverPhone: "9876543210"},
	} {
		_, err := f.svc.SubmitVehicleDetails(f.vendor(0), bid, in)
		if e, ok := err.(*Error); !ok || e.Code != "VALIDATION_ERROR" {
			t.Fatalf("%s: want VALIDATION_ERROR, got %v", name, err)
		}
	}
	res, err := f.svc.SubmitVehicleDetails(f.vendor(0), bid, VehicleDetailsInput{
		VehicleNumber: " hr 26  dk 1234 ", DriverName: "  Ravi   Kumar ", DriverPhone: "+91 98765 43210"})
	if err != nil || res.Request.StatusCode != BRConfirmed {
		t.Fatalf("manual details: %v %+v", err, res)
	}
	b := res.Bid
	if b.VehicleCode == nil || b.DriverCode != nil || deref(b.VehicleNumber) != "HR 26 DK 1234" ||
		deref(b.DriverName) != "Ravi Kumar" || deref(b.DriverPhone) != "+91 98765 43210" {
		t.Fatalf("bid view: %+v", b)
	}
	var src string
	if err := f.pool.QueryRow(context.Background(), `SELECT vehicle_source||' '||coalesce(vehicle_code,'-')||' '||vehicle_number||' '||driver_source||' '||driver_name
		FROM booking_vehicle_details WHERE booking_bid_code = $1`, bid).Scan(&src); err != nil || src != "MANUAL "+deref(b.VehicleCode)+" HR 26 DK 1234 MANUAL Ravi Kumar" {
		t.Fatalf("booking_vehicle_details row: %q %v", src, err)
	}
	// The typed-in vehicle is now in the vendor's fleet, as the requested type.
	var fleetRow string
	if err := f.pool.QueryRow(context.Background(), `SELECT carrier_code||' '||vehicle_type_code||' '||is_active FROM vehicles WHERE code = $1`,
		deref(b.VehicleCode)).Scan(&fleetRow); err != nil || fleetRow != f.carriers[0]+" "+f.truck+" true" {
		t.Fatalf("fleet vehicle: %q %v", fleetRow, err)
	}
	// The dispatcher sees the same vehicle and driver.
	for _, x := range f.reload(r.Code).Bids {
		if x.Code == bid && (deref(x.VehicleNumber) != "HR 26 DK 1234" || deref(x.DriverName) != "Ravi Kumar") {
			t.Fatalf("dispatcher view: %+v", x)
		}
	}

	// Typing the same registration again (other spacing) reuses the fleet vehicle; another carrier cannot use it.
	r3 := f.create(ApprovalManual)
	for _, i := range []int{0, 1} {
		if _, err := f.accept(r3, i, 40000+float64(i)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := f.svc.Approve(f.dispatch(), f.bidFor(r3, 1), ""); err != nil {
		t.Fatal(err)
	}
	_, err = f.svc.SubmitVehicleDetails(f.vendor(1), f.bidFor(r3, 1), VehicleDetailsInput{VehicleNumber: "HR26DK1234", DriverName: "A", DriverPhone: "9876543210"})
	wantCode(t, err, "VEHICLE_NOT_ELIGIBLE")
	r4 := f.create(ApprovalManual)
	if _, err := f.accept(r4, 0, 40000); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Approve(f.dispatch(), f.bidFor(r4, 0), ""); err != nil {
		t.Fatal(err)
	}
	again, err := f.svc.SubmitVehicleDetails(f.vendor(0), f.bidFor(r4, 0), VehicleDetailsInput{VehicleNumber: "hr26dk 1234", DriverCode: f.drivers[0][0]})
	if err != nil || deref(again.Bid.VehicleCode) != deref(b.VehicleCode) {
		t.Fatalf("same registration should reuse the vehicle: %v %+v", err, again.Bid)
	}

	// A fleet vehicle with a typed-in driver also works.
	r2 := f.create(ApprovalManual)
	if _, err := f.accept(r2, 0, 40000); err != nil {
		t.Fatal(err)
	}
	bid2 := f.bidFor(r2, 0)
	if _, err := f.svc.Approve(f.dispatch(), bid2, ""); err != nil {
		t.Fatal(err)
	}
	res, err = f.svc.SubmitVehicleDetails(f.vendor(0), bid2, VehicleDetailsInput{
		VehicleCode: f.vehicles[0][0], DriverName: "Suresh", DriverPhone: "9876543210"})
	if err != nil || deref(res.Bid.VehicleCode) != f.vehicles[0][0] || deref(res.Bid.DriverName) != "Suresh" || res.Bid.VehicleNumber == nil {
		t.Fatalf("mixed: %v %+v", err, res.Bid)
	}
	if err := f.pool.QueryRow(context.Background(), `SELECT vehicle_source||' '||vehicle_code||' '||driver_source
		FROM booking_vehicle_details WHERE booking_bid_code = $1`, bid2).Scan(&src); err != nil || src != "FLEET "+f.vehicles[0][0]+" MANUAL" {
		t.Fatalf("mixed row: %q %v", src, err)
	}
}
