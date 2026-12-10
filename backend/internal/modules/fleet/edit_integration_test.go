package fleet

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"testing"
	"time"

	"logistics/internal/database"
	"logistics/internal/shared/basemodel"
	apperrors "logistics/internal/shared/errors"
)

// TestEditCarrierAndVehicle runs against PostgreSQL (FLEET_TEST_DATABASE_URL, or BOOKINGS_TEST_DATABASE_URL).
func TestEditCarrierAndVehicle(t *testing.T) {
	url := os.Getenv("FLEET_TEST_DATABASE_URL")
	if url == "" {
		url = os.Getenv("BOOKINGS_TEST_DATABASE_URL")
	}
	if url == "" {
		t.Skip("set FLEET_TEST_DATABASE_URL to run the fleet integration tests")
	}
	ctx := basemodel.WithActor(context.Background(), "tester")
	pool, err := database.Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	svc := NewService(NewRepository(pool))
	tag := fmt.Sprint(time.Now().UnixNano())
	one := func(q string, args ...any) string {
		var code string
		if err := pool.QueryRow(ctx, q, args...).Scan(&code); err != nil {
			t.Fatal(err)
		}
		return code
	}
	truck := one("INSERT INTO vehicle_types (name) VALUES ($1) RETURNING code", "Truck "+tag)
	reefer := one("INSERT INTO vehicle_types (name) VALUES ($1) RETURNING code", "Reefer "+tag)
	city := one("INSERT INTO cities (name, state) VALUES ($1, 'Test') RETURNING code", "City "+tag)
	branch := one("INSERT INTO branches (name, city_code) VALUES ($1, $2) RETURNING code", "Branch "+tag, city)
	email := "ops@example.com"
	c, err := svc.CreateCarrier(ctx, CarrierInput{Name: "Edit Carrier " + tag, ContactEmail: &email})
	if err != nil {
		t.Fatal(err)
	}
	other, err := svc.CreateCarrier(ctx, CarrierInput{Name: "Other Carrier " + tag})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		bg := context.Background()
		_, _ = pool.Exec(bg, "DELETE FROM vehicles WHERE carrier_code = ANY($1)", []string{c.Code, other.Code})
		_, _ = pool.Exec(bg, "DELETE FROM carriers WHERE code = ANY($1)", []string{c.Code, other.Code})
		_, _ = pool.Exec(bg, "DELETE FROM branches WHERE code = $1", branch)
		_, _ = pool.Exec(bg, "DELETE FROM cities WHERE code = $1", city)
		_, _ = pool.Exec(bg, "DELETE FROM vehicle_types WHERE code = ANY($1)", []string{truck, reefer})
	})
	patch := func(body string) (Carrier, error) {
		var in CarrierPatch
		if err := json.Unmarshal([]byte(body), &in); err != nil {
			t.Fatal(err)
		}
		return svc.UpdateCarrier(ctx, c.Code, in)
	}

	// Details, types and branches; null clears a contact field.
	got, err := patch(fmt.Sprintf(`{"contactPhone": "+91 90000 00001", "contactEmail": null, "backupEmail": "backup@example.com", "vehicleTypeCodes": [%q], "branchCodes": [%q]}`, truck, branch))
	if err != nil {
		t.Fatal(err)
	}
	if got.ContactEmail != nil || deref(got.ContactPhone) != "+91 90000 00001" || deref(got.BackupEmail) != "backup@example.com" ||
		!slices.Equal(got.VehicleTypeCodes, []string{truck}) || !slices.Equal(got.BranchCodes, []string{branch}) {
		t.Fatalf("carrier not updated as asked: %+v", got)
	}
	if deref(got.UpdatedBy) != "tester" {
		t.Fatalf("updated_by = %q", deref(got.UpdatedBy))
	}
	// Fields left out stay as they are; empty lists clear the limits.
	if got, err = patch(`{"branchCodes": []}`); err != nil || len(got.BranchCodes) != 0 || !slices.Equal(got.VehicleTypeCodes, []string{truck}) {
		t.Fatalf("clearing branches: %v %+v", err, got)
	}
	for _, body := range []string{`{}`, `{"backupEmail": "not-an-email"}`, `{"vehicleTypeCodes": ["VTY-999999"]}`, `{"name": "  "}`} {
		if _, err := patch(body); !errors.Is(err, apperrors.ErrValidation) {
			t.Errorf("%s: want a validation error, got %v", body, err)
		}
	}
	if _, err := patch(fmt.Sprintf(`{"name": %q}`, "Other Carrier "+tag)); !errors.Is(err, apperrors.ErrConflict) {
		t.Errorf("duplicate name: want a conflict, got %v", err)
	}
	if _, err := svc.UpdateCarrier(ctx, "CAR-999999", CarrierPatch{IsActive: new(bool)}); !errors.Is(err, apperrors.ErrNotFound) {
		t.Errorf("unknown carrier: want not found, got %v", err)
	}
	if got, err = patch(`{"isActive": false}`); err != nil || got.IsActive == nil || *got.IsActive {
		t.Fatalf("switching the carrier off: %v", err)
	}
	if _, err = patch(`{"isActive": true}`); err != nil {
		t.Fatal(err)
	}

	// A carrier with no type limit keeps none when it adds a vehicle.
	if _, err := svc.CreateVehicle(ctx, other.Code, VehicleInput{RegistrationNumber: "EO " + tag[len(tag)-6:], VehicleTypeCode: truck}); err != nil {
		t.Fatal(err)
	}
	if o, err := svc.GetCarrier(ctx, other.Code); err != nil || len(o.VehicleTypeCodes) != 0 {
		t.Fatalf("an empty vehicle type list must stay empty (no limit), got %v %v", o.VehicleTypeCodes, err)
	}

	// Vehicles: size and trailers, type change syncs the carrier's types, switch off, duplicate registration.
	length := 6.1
	v, err := svc.CreateVehicle(ctx, c.Code, VehicleInput{RegistrationNumber: "ED " + tag[len(tag)-6:], VehicleTypeCode: truck, Length: &length})
	if err != nil {
		t.Fatal(err)
	}
	v2, err := svc.CreateVehicle(ctx, c.Code, VehicleInput{RegistrationNumber: "EE " + tag[len(tag)-6:], VehicleTypeCode: truck})
	if err != nil {
		t.Fatal(err)
	}
	vpatch := func(code, body string) (Vehicle, error) {
		var in VehiclePatch
		if err := json.Unmarshal([]byte(body), &in); err != nil {
			t.Fatal(err)
		}
		return svc.UpdateVehicle(ctx, code, in)
	}
	gv, err := vpatch(v.Code, fmt.Sprintf(`{"length": null, "capacity": 9.5, "trailerNumbers": ["tr 1", "TR 1", "tr 2"], "vehicleTypeCode": %q}`, reefer))
	if err != nil {
		t.Fatal(err)
	}
	if gv.Length != nil || gv.Capacity == nil || *gv.Capacity != 9.5 || !slices.Equal(gv.TrailerNumbers, []string{"TR 1", "TR 2"}) || deref(gv.VehicleTypeCode) != reefer {
		t.Fatalf("vehicle not updated as asked: %+v", gv)
	}
	car, err := svc.GetCarrier(ctx, c.Code)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(car.VehicleTypeCodes, reefer) {
		t.Fatalf("a new vehicle type must be added to the carrier's types, got %v", car.VehicleTypeCodes)
	}
	if gv, err = vpatch(v.Code, `{"isActive": false}`); err != nil || gv.IsActive == nil || *gv.IsActive {
		t.Fatalf("switching the vehicle off: %v", err)
	}
	if _, err := vpatch(v2.Code, fmt.Sprintf(`{"registrationNumber": %q}`, deref(v.RegistrationNumber))); !errors.Is(err, apperrors.ErrConflict) {
		t.Errorf("duplicate registration: want a conflict, got %v", err)
	}
	for _, body := range []string{`{}`, `{"capacity": 0}`, `{"vehicleTypeCode": "VTY-999999"}`} {
		if _, err := vpatch(v2.Code, body); !errors.Is(err, apperrors.ErrValidation) {
			t.Errorf("%s: want a validation error, got %v", body, err)
		}
	}
}

// TestEditVehicleType runs against PostgreSQL (FLEET_TEST_DATABASE_URL, or BOOKINGS_TEST_DATABASE_URL).
func TestEditVehicleType(t *testing.T) {
	url := os.Getenv("FLEET_TEST_DATABASE_URL")
	if url == "" {
		url = os.Getenv("BOOKINGS_TEST_DATABASE_URL")
	}
	if url == "" {
		t.Skip("set FLEET_TEST_DATABASE_URL to run the fleet integration tests")
	}
	ctx := basemodel.WithActor(context.Background(), "tester")
	pool, err := database.Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	svc := NewService(NewRepository(pool))
	tag := fmt.Sprint(time.Now().UnixNano())
	desc := "old"
	a, err := svc.CreateVehicleType(ctx, VehicleTypeInput{Name: "Type A " + tag, Description: &desc})
	if err != nil {
		t.Fatal(err)
	}
	b, err := svc.CreateVehicleType(ctx, VehicleTypeInput{Name: "Type B " + tag})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), "DELETE FROM vehicle_types WHERE code = ANY($1)", []string{a.Code, b.Code})
	})
	patch := func(code, body string) (VehicleType, error) {
		var in VehicleTypePatch
		if err := json.Unmarshal([]byte(body), &in); err != nil {
			t.Fatal(err)
		}
		return svc.UpdateVehicleType(ctx, code, in)
	}

	got, err := patch(a.Code, fmt.Sprintf(`{"name": "  Type A2 %s ", "description": null, "isActive": false}`, tag))
	if err != nil {
		t.Fatal(err)
	}
	if deref(got.Name) != "Type A2 "+tag || got.Description != nil || got.IsActive == nil || *got.IsActive || deref(got.UpdatedBy) != "tester" {
		t.Fatalf("vehicle type not updated as asked: %+v", got)
	}
	if active, err := svc.ActiveVehicleType(ctx, a.Code); err != nil || active {
		t.Fatalf("switched-off type still active: %v %v", active, err)
	}
	// Left-out fields stay; a duplicate name is a conflict; empty patch, blank name and unknown code are refused.
	if got, err = patch(a.Code, `{"isActive": true}`); err != nil || deref(got.Name) != "Type A2 "+tag {
		t.Fatalf("partial patch: %+v %v", got, err)
	}
	if _, err := patch(b.Code, fmt.Sprintf(`{"name": "Type A2 %s"}`, tag)); !errors.Is(err, apperrors.ErrConflict) {
		t.Fatalf("duplicate name: want conflict, got %v", err)
	}
	for _, body := range []string{`{}`, `{"name": "  "}`} {
		if _, err := patch(b.Code, body); err == nil || errors.Is(err, apperrors.ErrConflict) {
			t.Fatalf("%s: want a validation error, got %v", body, err)
		}
	}
	if _, err := patch("VTY-999999", `{"isActive": false}`); !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("unknown code: want not found, got %v", err)
	}
}
