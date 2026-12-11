package bookings

import (
	"testing"
	"time"
)

func TestBookingConfigVendorBidding(t *testing.T) {
	f := newFixture(t, Config{})
	ctx := f.dispatch()
	name := "Fixed dispatch " + f.tag
	config, err := f.svc.SaveBookingType(ctx, "", BookingTypeInput{Name: name, AllowVendorBidding: ptr(false)})
	if err != nil {
		t.Fatal(err)
	}

	now := time.Now().UTC()
	input := CreateRequestInput{
		BookingTypeCode: config.Code, OriginBranchCode: f.origin, DestinationBranchCode: f.dest,
		CustomerCode: f.customer, VehicleTypeCode: f.truck, BaseRate: rt("42000"),
		AppointmentTime: now.Add(24 * time.Hour), DeliveryTime: now.Add(30 * time.Hour),
		ApprovalMode: ApprovalManual, ExpiryInMin: 35, BidExpiryInMin: 9,
	}
	badApproval := input
	badApproval.ApprovalMode = ApprovalAutoLowestRate
	_, err = f.svc.CreateRequest(ctx, badApproval)
	wantCode(t, err, "VALIDATION_ERROR")

	fixed, err := f.svc.CreateRequest(ctx, input)
	if err != nil {
		t.Fatal(err)
	}
	if deref(fixed.BookingTypeCode) != config.Code || deref(fixed.BookingTypeName) != name ||
		deref(fixed.BidMode) != ModeAcceptOnly || deref(fixed.ApprovalMode) != ApprovalManual ||
		intv(fixed.ExpiryInMin) != 35 || intv(fixed.Bids[0].ExpiryInMin) != 9 {
		t.Fatalf("config must only change how vendors can respond: %+v", fixed)
	}

	newName := "Allow bids " + f.tag
	if _, err := f.svc.SaveBookingType(ctx, config.Code, BookingTypeInput{Name: newName, AllowVendorBidding: ptr(true)}); err != nil {
		t.Fatal(err)
	}
	competitive, err := f.svc.CreateRequest(ctx, input)
	if err != nil {
		t.Fatal(err)
	}
	if deref(competitive.BidMode) != ModeAcceptWithRate || deref(competitive.BookingTypeName) != newName {
		t.Fatalf("new booking did not apply the updated permission: %+v", competitive)
	}
	vendor := f.vendor(0)
	_, err = f.svc.Accept(vendor, f.bidFor(competitive, 0), StatusInput{Status: "ACCEPTED", Rate: rt("41000")})
	if err != nil {
		t.Fatal(err)
	}

	fixedBid := f.bidFor(fixed, 0)
	_, err = f.svc.Accept(vendor, fixedBid, StatusInput{Status: "ACCEPTED", Rate: rt("41000")})
	wantCode(t, err, "RATE_NOT_ALLOWED")
	if _, err := f.svc.Accept(vendor, fixedBid, StatusInput{Status: "ACCEPTED"}); err != nil {
		t.Fatal(err)
	}
	out, err := f.svc.Approve(ctx, fixedBid, "")
	if err != nil || out.Request.StatusCode != BRVehicleInfoPending {
		t.Fatalf("fixed-rate booking must still follow normal approval and confirmation: %+v, %v", out, err)
	}
	reloaded := f.reload(fixed.Code)
	if deref(reloaded.BookingTypeName) != name || deref(reloaded.BidMode) != ModeAcceptOnly {
		t.Fatalf("updating the config changed the historical booking: %+v", reloaded)
	}
}

func TestCustomBookingConfigSettings(t *testing.T) {
	f := newFixture(t, Config{})
	ctx := f.dispatch()
	fields, err := f.svc.ListBookingConfigFields(ctx)
	if err != nil {
		t.Fatal(err)
	}
	builtins := make(map[string]string)
	for _, field := range fields {
		if field.SettingKey != nil {
			builtins[*field.SettingKey] = field.Code
		}
	}
	if builtins["allowVendorBidding"] == "" || builtins["isActive"] == "" {
		t.Fatalf("missing built-in settings: %v", builtins)
	}

	name := "Proof required " + f.tag
	field, err := f.svc.SaveBookingConfigField(ctx, "", " "+name+" ")
	if err != nil || deref(field.Name) != name || field.SettingKey != nil {
		t.Fatalf("custom setting: %+v, %v", field, err)
	}
	_, err = f.svc.SaveBookingConfigField(ctx, "", "proof required "+f.tag)
	wantCode(t, err, "CONFLICT")

	input := BookingTypeInput{
		Name: "Custom booking config " + f.tag, AllowVendorBidding: ptr(true), IsActive: ptr(true),
		CustomSettings: map[string]*bool{field.Code: ptr(false)},
	}
	saved, err := f.svc.SaveBookingType(ctx, "", input)
	if value, ok := saved.CustomSettings[field.Code]; err != nil || !ok || value {
		t.Fatalf("save false: %+v, %v", saved.CustomSettings, err)
	}
	input.CustomSettings = map[string]*bool{field.Code: ptr(true)}
	if _, err := f.svc.SaveBookingType(ctx, saved.Code, input); err != nil {
		t.Fatal(err)
	}
	renamed, err := f.svc.SaveBookingConfigField(ctx, field.Code, "Renamed "+f.tag)
	if err != nil || renamed.Code != field.Code || deref(renamed.Name) != "Renamed "+f.tag {
		t.Fatalf("rename should preserve the field code: %+v, %v", renamed, err)
	}
	wantCode(t, f.svc.DeleteBookingConfigField(ctx, field.Code), "CONFLICT")
	wantCode(t, f.svc.DeleteBookingConfigField(ctx, builtins["isActive"]), "NOT_FOUND")
	_, err = f.svc.SaveBookingConfigField(ctx, builtins["allowVendorBidding"], name)
	wantCode(t, err, "NOT_FOUND")
	for _, invalid := range []map[string]*bool{
		{builtins["isActive"]: ptr(true)},
		{"BCF-999999999999": ptr(false)},
		{field.Code: nil},
	} {
		input.CustomSettings = invalid
		_, err := f.svc.SaveBookingType(ctx, saved.Code, input)
		wantCode(t, err, "VALIDATION_ERROR")
	}
	input.CustomSettings = nil
	saved, err = f.svc.SaveBookingType(ctx, saved.Code, input)
	if err != nil || !saved.CustomSettings[field.Code] {
		t.Fatalf("omitted settings should be preserved: %+v, %v", saved.CustomSettings, err)
	}
	input.CustomSettings = map[string]*bool{}
	saved, err = f.svc.SaveBookingType(ctx, saved.Code, input)
	if err != nil || len(saved.CustomSettings) != 0 {
		t.Fatalf("explicit empty settings should clear values: %+v, %v", saved.CustomSettings, err)
	}
	if err := f.svc.DeleteBookingConfigField(ctx, field.Code); err != nil {
		t.Fatal(err)
	}
	fields, err = f.svc.ListBookingConfigFields(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range fields {
		if item.Code == field.Code {
			t.Fatalf("deleted field still listed: %+v", item)
		}
	}
	input.CustomSettings = map[string]*bool{field.Code: ptr(true)}
	_, err = f.svc.SaveBookingType(ctx, saved.Code, input)
	wantCode(t, err, "VALIDATION_ERROR")
}

func TestBookingConfigRequestDefaults(t *testing.T) {
	f := newFixture(t, Config{})
	ctx := f.dispatch()
	_, err := f.svc.SaveBookingType(ctx, "", BookingTypeInput{Name: "Bad " + f.tag, AllowVendorBidding: ptr(false),
		RequestDefaults: RequestDefaults{ApprovalMode: ptr(ApprovalAutoLowestRate)}})
	wantCode(t, err, "VALIDATION_ERROR")
	_, err = f.svc.SaveBookingType(ctx, "", BookingTypeInput{Name: "Bad " + f.tag, AllowVendorBidding: ptr(true),
		RequestDefaults: RequestDefaults{MaxBidResponses: ptr(0), VehicleDetailsDueHours: ptr(200)}})
	wantCode(t, err, "VALIDATION_ERROR")

	config, err := f.svc.SaveBookingType(ctx, "", BookingTypeInput{Name: "Express " + f.tag, AllowVendorBidding: ptr(true),
		RequestDefaults: RequestDefaults{ApprovalMode: ptr(ApprovalManual), MaxBidResponses: ptr(2), RequestExpiryMin: ptr(45),
			BidExpiryMin: ptr(12), VehicleDetailsRequired: ptr(false), VehicleDetailsDueHours: ptr(3)}})
	if err != nil || intv(config.MaxBidResponses) != 2 || intv(config.RequestExpiryMin) != 45 || deref(config.ApprovalMode) != ApprovalManual {
		t.Fatalf("saved config: %+v, %v", config, err)
	}

	now := time.Now().UTC()
	// Approval and times left empty: the config fills them.
	req, err := f.svc.CreateRequest(ctx, CreateRequestInput{
		BookingTypeCode: config.Code, OriginBranchCode: f.origin, DestinationBranchCode: f.dest,
		CustomerCode: f.customer, VehicleTypeCode: f.truck, BaseRate: rt("42000"),
		AppointmentTime: now.Add(24 * time.Hour), DeliveryTime: now.Add(30 * time.Hour),
	})
	if err != nil {
		t.Fatal(err)
	}
	if intv(req.ExpiryInMin) != 45 || intv(req.Bids[0].ExpiryInMin) != 12 || intv(req.MaxBidResponses) != 2 ||
		deref(req.ApprovalMode) != ApprovalManual || req.VehicleDetailsRequired == nil || *req.VehicleDetailsRequired {
		t.Fatalf("request did not take the config defaults: %+v", req)
	}
	bid := f.bidFor(req, 0)
	if _, err := f.svc.Accept(f.vendor(0), bid, StatusInput{Status: "ACCEPTED", Rate: rt("41000")}); err != nil {
		t.Fatal(err)
	}
	out, err := f.svc.Approve(ctx, bid, "")
	if err != nil || out.Request.StatusCode != BRConfirmed {
		t.Fatalf("vehicle details not required: approval should confirm the booking: %+v, %v", out, err)
	}

	// A fixed-rate config ignores a max-offers value; editing back to defaults clears them.
	fixed, err := f.svc.SaveBookingType(ctx, config.Code, BookingTypeInput{Name: "Express " + f.tag, AllowVendorBidding: ptr(false),
		RequestDefaults: RequestDefaults{MaxBidResponses: ptr(5)}})
	if err != nil || fixed.MaxBidResponses != nil || fixed.RequestExpiryMin != nil || fixed.VehicleDetailsRequired != nil {
		t.Fatalf("fixed-rate config: %+v, %v", fixed, err)
	}
}
