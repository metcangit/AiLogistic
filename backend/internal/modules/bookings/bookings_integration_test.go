package bookings

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"logistics/internal/shared/money"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"logistics/internal/database"
	"logistics/internal/middleware"
	"logistics/internal/modules/bidpriorities"
	"logistics/internal/modules/fleet"
	"logistics/internal/modules/locations"
	"logistics/internal/rbac"
	apperrors "logistics/internal/shared/errors"
)

// BOOKINGS_TEST_DATABASE_URL must point to a disposable, migrated PostgreSQL database.
type fixture struct {
	t                 *testing.T
	pool              *pgxpool.Pool
	svc               *Service
	tag               string
	origin, dest      string
	customer          string
	truck, reefer     string
	carriers          []string // three carriers with a truck; a fourth with only a reefer
	vendors           []string // vendor user codes, same order
	vehicles, drivers [][]string
	dispatcher        string
}

func newFixture(t *testing.T, cfg Config) *fixture {
	t.Helper()
	url := os.Getenv("BOOKINGS_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("set BOOKINGS_TEST_DATABASE_URL to run the booking integration tests")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	pool, err := database.Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	f := &fixture{t: t, pool: pool, tag: strconv.FormatInt(time.Now().UnixNano(), 36)}
	one := func(sql string, args ...any) string {
		t.Helper()
		var code string
		if err := pool.QueryRow(ctx, sql, args...).Scan(&code); err != nil {
			t.Fatalf("fixture %q: %v", sql, err)
		}
		return code
	}
	city := one("INSERT INTO cities (name, state) VALUES ($1, 'Test') RETURNING code", "City "+f.tag)
	f.origin = one("INSERT INTO branches (name, city_code) VALUES ($1, $2) RETURNING code", "Origin "+f.tag, city)
	f.dest = one("INSERT INTO branches (name, city_code) VALUES ($1, $2) RETURNING code", "Dest "+f.tag, city)
	user := func(role, name string) string {
		return one(`INSERT INTO users (email, password_hash, full_name, role, username, is_active) VALUES ($1, 'x', $2, $3, $4, true) RETURNING code`,
			strings.ToLower(name)+"@"+f.tag+".invalid", name, role, strings.ToLower(name)+"-"+f.tag)
	}
	f.customer = user(rbac.RoleCustomer, "Customer")
	f.dispatcher = user(rbac.RoleDispatcher, "Dispatcher")
	if _, err := pool.Exec(ctx, "INSERT INTO user_branches (user_code, branch_code, is_default) VALUES ($1, $2, true)", f.dispatcher, f.origin); err != nil {
		t.Fatal(err)
	}
	f.truck = one("INSERT INTO vehicle_types (name) VALUES ($1) RETURNING code", "Truck "+f.tag)
	f.reefer = one("INSERT INTO vehicle_types (name) VALUES ($1) RETURNING code", "Reefer "+f.tag)
	for i := 0; i < 4; i++ {
		c := one("INSERT INTO carriers (name) VALUES ($1) RETURNING code", fmt.Sprintf("Carrier %d %s", i, f.tag))
		typ := f.truck
		if i == 3 {
			typ = f.reefer
		}
		v1 := one("INSERT INTO vehicles (registration_number, vehicle_type_code, carrier_code) VALUES ($1, $2, $3) RETURNING code", fmt.Sprintf("T%d-%s-A", i, f.tag), typ, c)
		v2 := one("INSERT INTO vehicles (registration_number, vehicle_type_code, carrier_code) VALUES ($1, $2, $3) RETURNING code", fmt.Sprintf("T%d-%s-B", i, f.tag), f.reefer, c)
		// Drivers are users with role driver (user type field executive) and the carrier they drive for.
		driver := func(n string) string {
			name := fmt.Sprintf("Driver%s%d", n, i)
			return one(`INSERT INTO users (email, password_hash, full_name, role, user_type, username, is_active, carrier_code) VALUES ($1, 'x', $2, $3, 'FIELD_EXECUTIVE', $4, true, $5) RETURNING code`,
				strings.ToLower(name)+"@"+f.tag+".invalid", name, rbac.RoleDriver, strings.ToLower(name)+"-"+f.tag, c)
		}
		d1, d2 := driver("A"), driver("B")
		name := fmt.Sprintf("Vendor%d", i)
		u := one(`INSERT INTO users (email, password_hash, full_name, role, username, is_active, carrier_code) VALUES ($1, 'x', $2, $3, $4, true, $5) RETURNING code`,
			strings.ToLower(name)+"@"+f.tag+".invalid", name, rbac.RoleVendor, strings.ToLower(name)+"-"+f.tag, c)
		f.carriers, f.vendors = append(f.carriers, c), append(f.vendors, u)
		f.vehicles, f.drivers = append(f.vehicles, []string{v1, v2}), append(f.drivers, []string{d1, d2})
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		for _, q := range []string{
			`DELETE FROM booking_bid_allocations WHERE booking_bid_code IN (SELECT code FROM booking_bids WHERE vendor_code = ANY($1))`,
			`DELETE FROM booking_bid_responses WHERE booking_bid_code IN (SELECT code FROM booking_bids WHERE vendor_code = ANY($1))`,
			`DELETE FROM booking_histories WHERE booking_request_code IN (SELECT booking_request_code FROM booking_bids WHERE vendor_code = ANY($1))`,
			`DELETE FROM booking_requests WHERE code IN (SELECT booking_request_code FROM booking_bids WHERE vendor_code = ANY($1))`,
			`DELETE FROM booking_bids WHERE vendor_code = ANY($1)`,
			`DELETE FROM vehicles WHERE carrier_code = ANY($1)`,
			`DELETE FROM bid_priorities WHERE carrier_code = ANY($1)`,
			`DELETE FROM carriers WHERE code = ANY($1)`,
		} {
			if _, err := pool.Exec(ctx, q, f.carriers); err != nil {
				t.Error("cleanup:", err)
			}
		}
		_, _ = pool.Exec(ctx, "DELETE FROM idempotency_keys WHERE user_code IN (SELECT code FROM users WHERE email LIKE $1)", "%@"+f.tag+".invalid")
		_, _ = pool.Exec(ctx, "DELETE FROM user_branches WHERE user_code = $1", f.dispatcher)
		_, _ = pool.Exec(ctx, "DELETE FROM users WHERE email LIKE $1", "%@"+f.tag+".invalid")
		_, _ = pool.Exec(ctx, "DELETE FROM vehicle_types WHERE code = ANY($1)", []string{f.truck, f.reefer})
		_, _ = pool.Exec(ctx, "DELETE FROM branches WHERE code = ANY($1)", []string{f.origin, f.dest})
		_, _ = pool.Exec(ctx, "DELETE FROM cities WHERE code = $1", city)
	})
	if cfg.BidMode == "" {
		cfg = Config{BidMode: ModeAcceptWithRate, MaxBidResponses: 3, RequestExpiryMin: 60, BidExpiryMin: 15, VehicleInfoHours: 6}
	}
	f.svc = NewService(NewRepository(pool), fleet.NewService(fleet.NewRepository(pool)), locations.NewService(locations.NewRepository(pool)), bidpriorities.NewService(bidpriorities.NewRepository(pool)), cfg)
	return f
}

func (f *fixture) as(userCode, role string) context.Context {
	return middleware.WithAuthUser(context.Background(), middleware.AuthUser{Code: userCode, Username: role + "-" + f.tag, Role: role})
}
func (f *fixture) dispatch() context.Context { return f.as(f.dispatcher, rbac.RoleDispatcher) }
func (f *fixture) vendor(i int) context.Context {
	return f.as(f.vendors[i], rbac.RoleVendor)
}

func (f *fixture) create(mode string) BookingRequest {
	f.t.Helper()
	r, err := f.svc.CreateRequest(f.dispatch(), CreateRequestInput{
		OriginBranchCode: f.origin, DestinationBranchCode: f.dest, CustomerCode: f.customer, VehicleTypeCode: f.truck,
		AppointmentTime: time.Now().Add(24 * time.Hour), DeliveryTime: time.Now().Add(34 * time.Hour), BaseRate: rt("42000"), ApprovalMode: mode,
	})
	if err != nil {
		f.t.Fatal("create request:", err)
	}
	return r
}

func (f *fixture) bidFor(r BookingRequest, vendor int) string {
	for _, b := range r.Bids {
		if deref(b.VendorCode) == f.carriers[vendor] {
			return b.Code
		}
	}
	f.t.Fatalf("no bid for vendor %d", vendor)
	return ""
}

func (f *fixture) accept(r BookingRequest, vendor int, rate float64) (BidActionResult, error) {
	return f.svc.Accept(f.vendor(vendor), f.bidFor(r, vendor), StatusInput{Status: "ACCEPTED", Rate: rtf(rate)})
}

func (f *fixture) reload(code string) BookingRequest {
	f.t.Helper()
	r, err := f.svc.GetRequest(context.Background(), code)
	if err != nil {
		f.t.Fatal(err)
	}
	return r
}

func wantCode(t *testing.T, err error, code string) {
	t.Helper()
	e, ok := asBookingError(err)
	if !ok || e.Code != code {
		t.Fatalf("want error %s, got %v", code, err)
	}
}

func bidStatus(r BookingRequest, code string) string {
	for _, b := range r.Bids {
		if b.Code == code {
			return deref(b.StatusCode)
		}
	}
	return ""
}

func TestBroadcastAndValidation(t *testing.T) {
	f := newFixture(t, Config{})
	r := f.create(ApprovalManual)
	if deref(r.StatusCode) != BRPendingBID || len(r.Bids) != 3 {
		t.Fatalf("want BR_PENDING_BID with 3 bids (carriers owning the type), got %s with %d", deref(r.StatusCode), len(r.Bids))
	}
	for _, b := range r.Bids {
		if deref(b.VendorCode) == f.carriers[3] {
			t.Fatal("a carrier without the vehicle type received a bid")
		}
	}
	// No carrier owns a third type: nothing is created.
	empty := ""
	if err := f.pool.QueryRow(context.Background(), "INSERT INTO vehicle_types (name) VALUES ($1) RETURNING code", "Empty "+f.tag).Scan(&empty); err != nil {
		t.Fatal(err)
	}
	defer f.pool.Exec(context.Background(), "DELETE FROM vehicle_types WHERE code = $1", empty)
	_, err := f.svc.CreateRequest(f.dispatch(), CreateRequestInput{OriginBranchCode: f.origin, DestinationBranchCode: f.dest, CustomerCode: f.customer,
		VehicleTypeCode: empty, AppointmentTime: time.Now().Add(time.Hour), DeliveryTime: time.Now().Add(2 * time.Hour), BaseRate: rt("1")})
	wantCode(t, err, "NO_ELIGIBLE_VENDOR")
	_, err = f.svc.CreateRequest(f.dispatch(), CreateRequestInput{OriginBranchCode: f.origin, DestinationBranchCode: f.origin, CustomerCode: f.customer,
		VehicleTypeCode: f.truck, AppointmentTime: time.Now().Add(2 * time.Hour), DeliveryTime: time.Now().Add(time.Hour), BaseRate: rt("0")})
	e, _ := asBookingError(err)
	if e == nil || e.Code != "VALIDATION_ERROR" || len(e.Details) < 2 || e.Details["destinationBranchCode"] != nil {
		t.Fatalf("want field errors for delivery before appointment and zero rate (same branch is allowed); got %v", err)
	}
}

func TestAcceptRulesAndRanking(t *testing.T) {
	f := newFixture(t, Config{})
	r := f.create(ApprovalManual)
	_, err := f.svc.Accept(f.vendor(0), f.bidFor(r, 0), StatusInput{Status: "ACCEPTED"})
	wantCode(t, err, "RATE_REQUIRED")
	_, err = f.svc.Accept(f.vendor(1), f.bidFor(r, 0), StatusInput{Status: "ACCEPTED", Rate: rt("1")})
	wantCode(t, err, "FORBIDDEN")
	stale := 99
	_, err = f.svc.Accept(f.vendor(0), f.bidFor(r, 0), StatusInput{Status: "ACCEPTED", Rate: rt("40000"), Version: &stale})
	wantCode(t, err, "STALE_VERSION")

	res, err := f.accept(r, 0, 41000)
	if err != nil || res.Request.StatusCode != BRPendingApproval || deref(res.Bid.StatusCode) != BBAccepted {
		t.Fatalf("first accept: %v %+v", err, res)
	}
	_, err = f.accept(r, 0, 40000)
	wantCode(t, err, "INVALID_TRANSITION")
	if _, err := f.accept(r, 1, 39000); err != nil {
		t.Fatal(err)
	}
	r = f.reload(r.Code)
	if intv(r.Bids[0].Rank) != 1 || deref(r.Bids[0].VendorCode) != f.carriers[1] {
		t.Fatalf("lowest rate must rank first, got %+v", r.Bids[0])
	}
	// Rate updates: max 3 responses per bid including the first.
	for _, rate := range []float64{38000, 37000} {
		if _, err := f.svc.UpdateRate(f.vendor(0), f.bidFor(r, 0), RateInput{Rate: rtf(rate)}); err != nil {
			t.Fatal(err)
		}
	}
	_, err = f.svc.UpdateRate(f.vendor(0), f.bidFor(r, 0), RateInput{Rate: rt("36000")})
	wantCode(t, err, "RATE_UPDATE_LIMIT_REACHED")
	resp, err := f.svc.Responses(f.vendor(0), f.bidFor(r, 0))
	if err != nil || len(resp) != 3 || intv(resp[2].Rank) != 1 {
		t.Fatalf("want 3 responses with the last ranked 1, got %v %+v", err, resp)
	}
	if _, err := f.svc.Responses(f.vendor(1), f.bidFor(r, 0)); err == nil {
		t.Fatal("a vendor must not read another vendor's rate history")
	}
	// A vendor's view of the request hides other vendors' rates.
	b, err := f.svc.GetBid(f.vendor(1), f.bidFor(r, 1))
	if err != nil || b.Request.BestRate != nil || b.Request.AcceptedCount != nil {
		t.Fatalf("vendor view must hide best rate and counts: %v %+v", err, b.Request)
	}
}

func TestTwoVendorsAcceptAtOnce(t *testing.T) {
	f := newFixture(t, Config{})
	r := f.create(ApprovalManual)
	var wg sync.WaitGroup
	errs := make([]error, 3)
	for i := 0; i < 3; i++ {
		wg.Add(1)
		go func(i int) { defer wg.Done(); _, errs[i] = f.accept(r, i, float64(40000-i*500)) }(i)
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	r = f.reload(r.Code)
	ranks := map[int]bool{}
	for _, b := range r.Bids {
		ranks[intv(b.Rank)] = true
	}
	if deref(r.StatusCode) != BRPendingApproval || !ranks[1] || !ranks[2] || !ranks[3] {
		t.Fatalf("want pending approval with ranks 1..3, got %s %v", deref(r.StatusCode), ranks)
	}
	moves := 0
	for _, h := range r.History {
		if strings.Contains(deref(h.Text), "accepted") {
			moves++
		}
	}
	if moves != 3 {
		t.Fatalf("want 3 accept history rows, got %d", moves)
	}
	// Each bid has its own log, starting with when it was sent.
	for _, b := range r.Bids {
		sent := 0
		for _, h := range r.History {
			if deref(h.BookingBidCode) == b.Code && strings.HasPrefix(deref(h.Text), "Bid sent to ") {
				sent++
			}
		}
		if sent != 1 {
			t.Fatalf("bid %s: want 1 'sent' history row, got %d", b.Code, sent)
		}
	}
}

func TestApproveRacingAccept(t *testing.T) {
	f := newFixture(t, Config{})
	r := f.create(ApprovalManual)
	if _, err := f.accept(r, 0, 40000); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	var approveErr, acceptErr error
	wg.Add(2)
	go func() { defer wg.Done(); _, approveErr = f.svc.Approve(f.dispatch(), f.bidFor(r, 0), "") }()
	go func() { defer wg.Done(); _, acceptErr = f.accept(r, 1, 39000) }()
	wg.Wait()
	if approveErr != nil {
		t.Fatal(approveErr)
	}
	if acceptErr != nil {
		wantCode(t, acceptErr, "REQUEST_CLOSED")
	}
	r = f.reload(r.Code)
	if deref(r.StatusCode) != BRVehicleInfoPending || bidStatus(r, f.bidFor(r, 0)) != BBApproved {
		t.Fatalf("approve must win: %s", deref(r.StatusCode))
	}
	for _, b := range r.Bids {
		if s := deref(b.StatusCode); s == BBPending || s == BBAccepted {
			t.Fatalf("bid %s left open after approval: %s", b.Code, s)
		}
	}
}

func TestApproveVehicleAndCancelRules(t *testing.T) {
	f := newFixture(t, Config{})
	r := f.create(ApprovalManual)
	_, err := f.svc.Approve(f.dispatch(), f.bidFor(r, 0), "")
	wantCode(t, err, "INVALID_TRANSITION")
	if _, err := f.accept(r, 0, 40000); err != nil {
		t.Fatal(err)
	}
	_, err = f.svc.Approve(f.dispatch(), f.bidFor(r, 1), "")
	wantCode(t, err, "INVALID_TRANSITION") // still pending, not accepted
	res, err := f.svc.Approve(f.dispatch(), f.bidFor(r, 0), "good record")
	if err != nil || len(res.RejectedBidCodes) != 2 {
		t.Fatalf("approve: %v %+v", err, res)
	}
	bidCode := f.bidFor(r, 0)
	_, err = f.svc.SubmitVehicleDetails(f.vendor(0), bidCode, VehicleDetailsInput{VehicleCode: f.vehicles[0][1], DriverCode: f.drivers[0][0]})
	wantCode(t, err, "VEHICLE_NOT_ELIGIBLE") // wrong type
	_, err = f.svc.SubmitVehicleDetails(f.vendor(0), bidCode, VehicleDetailsInput{VehicleCode: f.vehicles[1][0], DriverCode: f.drivers[0][0]})
	wantCode(t, err, "VEHICLE_NOT_ELIGIBLE") // another carrier's truck
	_, err = f.svc.SubmitVehicleDetails(f.vendor(0), bidCode, VehicleDetailsInput{VehicleCode: f.vehicles[0][0], DriverCode: f.drivers[0][0], HelperDriverCode: &f.drivers[0][0]})
	wantCode(t, err, "DRIVER_NOT_ELIGIBLE")
	_, err = f.svc.SubmitVehicleDetails(f.vendor(0), bidCode, VehicleDetailsInput{VehicleCode: f.vehicles[0][0], DriverCode: f.drivers[1][0]})
	wantCode(t, err, "DRIVER_NOT_ELIGIBLE")
	res, err = f.svc.SubmitVehicleDetails(f.vendor(0), bidCode, VehicleDetailsInput{VehicleCode: f.vehicles[0][0], DriverCode: f.drivers[0][0], HelperDriverCode: &f.drivers[0][1]})
	if err != nil || res.Request.StatusCode != BRConfirmed || deref(res.Bid.StatusCode) != BBConfirmed {
		t.Fatalf("vehicle details: %v %+v", err, res)
	}
	_, err = f.svc.Cancel(f.dispatch(), r.Code, "")
	wantCode(t, err, "INVALID_TRANSITION")

	c := f.create(ApprovalManual)
	if _, err := f.accept(c, 2, 40000); err != nil {
		t.Fatal(err)
	}
	c, err = f.svc.Cancel(f.dispatch(), c.Code, "Customer withdrew")
	if err != nil || deref(c.StatusCode) != BRCancelled {
		t.Fatal(err)
	}
	for _, b := range c.Bids {
		if deref(b.StatusCode) != BBCancelled {
			t.Fatalf("bid %s not cancelled: %s", b.Code, deref(b.StatusCode))
		}
	}
	_, err = f.accept(c, 0, 1)
	wantCode(t, err, "REQUEST_CLOSED")
}

func TestUniqueBidPerVendor(t *testing.T) {
	f := newFixture(t, Config{})
	r := f.create(ApprovalManual)
	_, err := f.pool.Exec(context.Background(), "INSERT INTO booking_bids (booking_request_code, vendor_code) VALUES ($1, $2)", r.Code, f.carriers[0])
	if err == nil || !strings.Contains(err.Error(), "booking_bids_request_vendor_key") {
		t.Fatalf("second bid for the same vendor and request must be refused, got %v", err)
	}
}

func TestExpiryAndAutoApproval(t *testing.T) {
	f := newFixture(t, Config{})
	expire := func(code string) {
		if _, err := f.pool.Exec(context.Background(), "UPDATE booking_requests SET expiry_datetime = now() - interval '1 minute' WHERE code = $1", code); err != nil {
			t.Fatal(err)
		}
	}
	nobody := f.create(ApprovalManual)
	manual := f.create(ApprovalManual)
	lowest := f.create(ApprovalAutoLowestRate)
	for _, x := range []struct {
		r    BookingRequest
		v    int
		rate float64
	}{{manual, 0, 40000}, {lowest, 0, 40000}, {lowest, 1, 38000}} {
		if _, err := f.accept(x.r, x.v, x.rate); err != nil {
			t.Fatal(err)
		}
	}
	expire(nobody.Code)
	expire(manual.Code)
	expire(lowest.Code)
	_, err := f.accept(nobody, 0, 1)
	wantCode(t, err, "BID_EXPIRED")
	processed, err := f.svc.Expire(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !containsAll(processed, nobody.Code, manual.Code, lowest.Code) {
		t.Fatalf("expiry processed %v", processed)
	}
	if got := f.reload(nobody.Code); deref(got.StatusCode) != BRExpired || bidStatus(got, f.bidFor(got, 0)) != BBExpired {
		t.Fatalf("no accepted bid: want BR_EXPIRED, got %s", deref(got.StatusCode))
	}
	if got := f.reload(manual.Code); deref(got.StatusCode) != BRPendingApproval || bidStatus(got, f.bidFor(got, 1)) != BBExpired {
		t.Fatalf("manual with an accept: want pending approval with pending bids expired, got %s", deref(got.StatusCode))
	}
	if got := f.reload(lowest.Code); deref(got.StatusCode) != BRVehicleInfoPending || bidStatus(got, f.bidFor(got, 1)) != BBApproved {
		t.Fatalf("AUTO_LOWEST_RATE: want the lowest bid approved, got %s", deref(got.StatusCode))
	}
	again, err := f.svc.Expire(context.Background())
	if err != nil || containsAll(again, manual.Code) {
		t.Fatalf("a second run must leave handled requests alone: %v %v", again, err)
	}

	first := f.create(ApprovalAutoFirstAccept)
	res, err := f.accept(first, 2, 41000)
	if err != nil || !res.AutoApproved || res.Request.StatusCode != BRVehicleInfoPending {
		t.Fatalf("AUTO_FIRST_ACCEPT: %v %+v", err, res)
	}
}

func TestAcceptOnlyMode(t *testing.T) {
	f := newFixture(t, Config{BidMode: ModeAcceptOnly, MaxBidResponses: 1, RequestExpiryMin: 60, BidExpiryMin: 15, VehicleInfoHours: 6})
	r := f.create(ApprovalManual)
	_, err := f.accept(r, 0, 100)
	wantCode(t, err, "RATE_NOT_ALLOWED")
	if _, err := f.svc.Accept(f.vendor(0), f.bidFor(r, 0), StatusInput{Status: "ACCEPTED"}); err != nil {
		t.Fatal(err)
	}
	_, err = f.svc.UpdateRate(f.vendor(0), f.bidFor(r, 0), RateInput{Rate: rt("5")})
	wantCode(t, err, "RATE_NOT_ALLOWED")
}

// HTTP: role guards and Idempotency-Key replay through the real routes.
func TestRoutesPermissionsAndIdempotency(t *testing.T) {
	f := newFixture(t, Config{})
	users := map[string]middleware.AuthUser{
		"dispatcher": {Code: f.dispatcher, Username: "disp-" + f.tag, Role: rbac.RoleDispatcher},
		"vendor":     {Code: f.vendors[0], Username: "vend-" + f.tag, Role: rbac.RoleVendor},
	}
	auth := middleware.Auth(func(_ context.Context, token string) (string, string, string, error) {
		u, ok := users[token]
		if !ok {
			return "", "", "", errors.New("bad token")
		}
		return u.Code, u.Username, u.Role, nil
	})
	h := NewHandler(f.svc, slog.New(slog.NewTextHandler(io.Discard, nil)), auth, "")
	router := chi.NewRouter()
	h.RegisterRoutes(router)
	call := func(who, method, path, key string, body any) (int, map[string]any) {
		raw, _ := json.Marshal(body)
		req := httptest.NewRequest(method, path, bytes.NewReader(raw))
		req.Header.Set("Authorization", "Bearer "+who)
		req.Header.Set("Content-Type", "application/json")
		if key != "" {
			req.Header.Set("Idempotency-Key", key)
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		var out map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}
	body := map[string]any{"originBranchCode": f.origin, "destinationBranchCode": f.dest, "customerCode": f.customer, "vehicleTypeCode": f.truck,
		"appointmentTime": time.Now().Add(24 * time.Hour).UTC().Format(time.RFC3339), "deliveryTime": time.Now().Add(30 * time.Hour).UTC().Format(time.RFC3339), "baseRate": "42000.00"}
	if code, _ := call("vendor", http.MethodPost, "/booking-requests", "", body); code != http.StatusForbidden {
		t.Fatalf("vendor creating a request: want 403, got %d", code)
	}
	if code, out := call("dispatcher", http.MethodPost, "/booking-requests", "", body); code != http.StatusBadRequest || out["error"].(map[string]any)["code"] != "VALIDATION_ERROR" {
		t.Fatalf("booking write without idempotency key: got %d %v", code, out)
	}
	key := "k-" + f.tag
	code1, first := call("dispatcher", http.MethodPost, "/booking-requests", key, body)
	code2, second := call("dispatcher", http.MethodPost, "/booking-requests", key, body)
	if code1 != http.StatusCreated || code2 != http.StatusCreated {
		t.Fatalf("create: %d then %d (%v)", code1, code2, first)
	}
	c1, c2 := first["data"].(map[string]any)["code"], second["data"].(map[string]any)["code"]
	if c1 != c2 {
		t.Fatalf("a repeated Idempotency-Key must return the first request, got %v and %v", c1, c2)
	}
	body["baseRate"] = "43000.00"
	if code, out := call("dispatcher", http.MethodPost, "/booking-requests", key, body); code != http.StatusUnprocessableEntity || out["error"].(map[string]any)["code"] != "IDEMPOTENCY_KEY_REUSED" {
		t.Fatalf("reused key with another body: %d %v", code, out)
	}
	r := f.reload(c1.(string))
	rebroadcastPath := "/booking-requests/" + r.Code + "/rebroadcast"
	if code, _ := call("vendor", http.MethodPost, rebroadcastPath, "", nil); code != http.StatusForbidden {
		t.Fatalf("vendor rebroadcasting a request: want 403, got %d", code)
	}
	if _, err := f.pool.Exec(t.Context(), "UPDATE vehicles SET vehicle_type_code = $1 WHERE code = $2", f.truck, f.vehicles[3][0]); err != nil {
		t.Fatal(err)
	}
	for _, replay := range []struct {
		key   string
		added float64
	}{{"rebroadcast", 1}, {"rebroadcast", 1}, {"rebroadcast-again", 0}} {
		code, out := call("dispatcher", http.MethodPost, rebroadcastPath, replay.key, nil)
		if code != http.StatusOK || out["data"].(map[string]any)["addedBidCount"] != replay.added {
			t.Fatalf("rebroadcast: got %d %v, want 200 with %v new bids", code, out, replay.added)
		}
	}
	r = f.reload(r.Code)
	if len(r.Bids) != 4 || bidStatus(r, f.bidFor(r, 3)) != BBPending {
		t.Fatalf("want four total bids with the newly eligible vendor pending, got %+v", r.Bids)
	}
	bid := f.bidFor(r, 0)
	if code, _ := call("dispatcher", http.MethodPatch, "/booking-bids/"+bid+"/status", "", map[string]any{"status": "ACCEPTED", "rate": "1.00"}); code != http.StatusForbidden {
		t.Fatalf("dispatcher answering a bid: want 403, got %d", code)
	}
	// Rates are JSON strings (CLAUDE.md); a bare number is refused.
	if code, _ := call("vendor", http.MethodPatch, "/booking-bids/"+bid+"/status", "invalid-rate", map[string]any{"status": "ACCEPTED", "rate": 40000}); code != http.StatusBadRequest {
		t.Fatalf("rate as a JSON number: want 400, got %d", code)
	}
	code, out := call("vendor", http.MethodPatch, "/booking-bids/"+bid+"/status", "accept-bid", map[string]any{"status": "ACCEPTED", "rate": "40000.00", "version": 1})
	if code != http.StatusOK {
		t.Fatalf("vendor accept: %d %v", code, out)
	}
	if got := out["data"].(map[string]any)["bid"].(map[string]any)["rate"]; got != "40000.00" {
		t.Fatalf("rate in the response must be the string \"40000.00\", got %#v", got)
	}
	code, out = call("vendor", http.MethodPatch, "/booking-bids/"+bid+"/status", "accept-again", map[string]any{"status": "ACCEPTED", "rate": "40000.00"})
	if code != http.StatusConflict || out["error"].(map[string]any)["details"].(map[string]any)["current"] != BBAccepted {
		t.Fatalf("second accept: want 409 INVALID_TRANSITION with details.current, got %d %v", code, out)
	}
	if code, _ := call("vendor", http.MethodGet, "/booking-requests", "", nil); code != http.StatusForbidden {
		t.Fatalf("vendor listing requests: want 403, got %d", code)
	}
	code, out = call("vendor", http.MethodGet, "/booking-bids", "", nil)
	if code != http.StatusOK || len(out["data"].([]any)) == 0 {
		t.Fatalf("vendor inbox: %d %v", code, out)
	}
	if code, _ := call("vendor", http.MethodPost, "/internal/jobs/expire", "", nil); code != http.StatusForbidden {
		t.Fatalf("vendor running jobs: want 403, got %d", code)
	}
	if code, _ := call("dispatcher", http.MethodPost, "/internal/jobs/expire", "", nil); code != http.StatusOK {
		t.Fatalf("dispatcher running expiry: want 200, got %d", code)
	}
}

func containsAll(list []string, want ...string) bool {
	for _, w := range want {
		found := false
		for _, x := range list {
			if x == w {
				found = true
			}
		}
		if !found {
			return false
		}
	}
	return true
}

func TestPriorityWriteChecksCarrierEligibility(t *testing.T) {
	f := newFixture(t, Config{})
	ctx, cancel := context.WithTimeout(f.dispatch(), 10*time.Second)
	defer cancel()
	priorities := bidpriorities.NewService(bidpriorities.NewRepository(f.pool))
	input := bidpriorities.PriorityInput{OriginBranchCode: f.origin, DestinationBranchCode: f.dest, VehicleTypeCode: f.truck, Priority: 1}
	_, err := f.pool.Exec(ctx, "UPDATE carriers SET vehicle_type_codes = ARRAY[$2::text] WHERE code = $1", f.carriers[0], f.reefer)
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.pool.Exec(ctx, "UPDATE carriers SET branch_codes = ARRAY[$2::text] WHERE code = $1", f.carriers[1], f.dest)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		carrier string
		message string
	}{
		{f.carriers[0], "allowed vehicle types"},
		{f.carriers[1], "served branches"},
		{f.carriers[3], "needs an active vehicle"},
	} {
		input.CarrierCode = tc.carrier
		_, err := priorities.CreatePriority(ctx, input)
		if !errors.Is(err, apperrors.ErrValidation) || !strings.Contains(err.Error(), tc.message) {
			t.Errorf("expected %q for carrier %s, got %v", tc.message, tc.carrier, err)
		}
	}

	input.CarrierCode = f.carriers[2]
	saved, err := priorities.CreatePriority(ctx, input)
	if err != nil {
		t.Fatalf("eligible carrier with empty type and branch lists: %v", err)
	}
	if _, err := priorities.UpdatePriority(ctx, saved.Code, bidpriorities.PriorityUpdate{Priority: ptr(2)}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, "UPDATE vehicles SET is_active = false WHERE code = $1", f.vehicles[2][0]); err != nil {
		t.Fatal(err)
	}
	_, err = priorities.UpdatePriority(ctx, saved.Code, bidpriorities.PriorityUpdate{Priority: ptr(3)})
	if !errors.Is(err, apperrors.ErrValidation) {
		t.Fatalf("ineligible priority change: %v", err)
	}
	disabled, err := priorities.UpdatePriority(ctx, saved.Code, bidpriorities.PriorityUpdate{IsActive: ptr(false)})
	if err != nil || intv(disabled.Priority) != 2 || disabled.IsActive == nil || *disabled.IsActive {
		t.Fatalf("disable should work without applying rejected priority: %+v, %v", disabled, err)
	}
	_, err = priorities.UpdatePriority(ctx, saved.Code, bidpriorities.PriorityUpdate{IsActive: ptr(true)})
	if !errors.Is(err, apperrors.ErrValidation) {
		t.Fatalf("ineligible reactivation: %v", err)
	}
}

// TestPriorityEscalation: vendors on priority 1 are asked together; only when all of them expired or declined
// does priority 2 get bids, and when no priority is left the request expires.
func TestPriorityEscalation(t *testing.T) {
	f := newFixture(t, Config{})
	ctx := context.Background()
	for _, row := range []struct {
		carrier  int
		priority int
	}{{0, 1}, {1, 1}, {2, 2}} {
		if _, err := f.pool.Exec(ctx, `INSERT INTO bid_priorities (origin_branch_code, destination_branch_code, vehicle_type_code, carrier_code, priority, is_active)
			VALUES ($1, $2, $3, $4, $5, true)`, f.origin, f.dest, f.truck, f.carriers[row.carrier], row.priority); err != nil {
			t.Fatal(err)
		}
	}
	r := f.create(ApprovalManual)
	if len(r.Bids) != 2 || intv(r.Bids[0].Priority) != 1 || intv(r.CurrentPriority) != 1 {
		t.Fatalf("priority 1 must have exactly its two vendors, got %d bids", len(r.Bids))
	}
	if r.Bids[0].ExpiryInMin == nil || *r.Bids[0].ExpiryInMin != 15 || r.ExpiryInMin == nil || *r.ExpiryInMin != 60 {
		t.Fatal("default expiry must be 15 min for a bid and 60 min for a request")
	}
	expireBid := func(vendor int) {
		if _, err := f.pool.Exec(ctx, "UPDATE booking_bids SET expiry_datetime = now() - interval '1 minute' WHERE code = $1", f.bidFor(f.reload(r.Code), vendor)); err != nil {
			t.Fatal(err)
		}
		if _, err := f.svc.Expire(ctx); err != nil {
			t.Fatal(err)
		}
	}
	expireBid(0)
	if got := f.reload(r.Code); len(got.Bids) != 2 || intv(got.CurrentPriority) != 1 {
		t.Fatal("one vendor of priority 1 is still open, so nothing may escalate")
	}
	expireBid(1)
	got := f.reload(r.Code)
	if len(got.Bids) != 3 || intv(got.CurrentPriority) != 2 || deref(got.StatusCode) != BRPendingBID {
		t.Fatalf("all of priority 1 expired: want priority 2 asked, got %d bids at priority %d", len(got.Bids), intv(got.CurrentPriority))
	}
	if st := bidStatus(got, f.bidFor(got, 2)); st != BBPending {
		t.Fatalf("priority 2 bid must be pending, got %s", st)
	}
	expireBid(2)
	if got := f.reload(r.Code); deref(got.StatusCode) != BRExpired {
		t.Fatalf("no priority left: want BR_EXPIRED, got %s", deref(got.StatusCode))
	}
}

func TestRebroadcastPreservesPriorityAndExistingBids(t *testing.T) {
	f := newFixture(t, Config{})
	addPriority := func(carrier, priority int) {
		t.Helper()
		if _, err := f.pool.Exec(t.Context(), `INSERT INTO bid_priorities
			(origin_branch_code, destination_branch_code, vehicle_type_code, carrier_code, priority)
			VALUES ($1, $2, $3, $4, $5)`, f.origin, f.dest, f.truck, f.carriers[carrier], priority); err != nil {
			t.Fatal(err)
		}
	}
	addPriority(0, 1)
	addPriority(2, 2)
	r := f.create(ApprovalManual)
	if result, err := f.svc.Rebroadcast(f.dispatch(), r.Code); err != nil || result.AddedBidCount != 0 {
		t.Fatalf("rebroadcast must leave priority 2 for later: %+v, %v", result, err)
	}
	if _, err := f.accept(r, 0, 40000); err != nil {
		t.Fatal(err)
	}
	addPriority(1, 1)
	deadline := time.Now().UTC().Truncate(time.Second).Add(3 * time.Minute)
	if _, err := f.pool.Exec(t.Context(), "UPDATE booking_requests SET expiry_datetime = $2 WHERE code = $1", r.Code, deadline); err != nil {
		t.Fatal(err)
	}

	type outcome struct {
		result RebroadcastResult
		err    error
	}
	start := make(chan struct{})
	outcomes := make(chan outcome, 2)
	for range 2 {
		go func() {
			<-start
			result, err := f.svc.Rebroadcast(f.dispatch(), r.Code)
			outcomes <- outcome{result, err}
		}()
	}
	close(start)
	var added int
	for range 2 {
		out := <-outcomes
		if out.err != nil {
			t.Fatal(out.err)
		}
		added += out.result.AddedBidCount
	}
	if added != 1 {
		t.Fatalf("concurrent rebroadcasts sent %d bids, want 1", added)
	}

	updated := f.reload(r.Code)
	if len(updated.Bids) != 2 || deref(updated.StatusCode) != BRPendingApproval ||
		intv(updated.CurrentPriority) != 1 || updated.ExpiryDatetime == nil || !deadline.Equal(*updated.ExpiryDatetime) {
		t.Fatalf("rebroadcast changed the request or sent the wrong number of bids: %+v", updated)
	}
	winnerCode, newCode := f.bidFor(updated, 0), f.bidFor(updated, 1)
	if bidStatus(updated, winnerCode) != BBAccepted || bidStatus(updated, newCode) != BBPending {
		t.Fatal("the accepted bid should stay accepted and the new bid should be pending")
	}
	for _, bid := range updated.Bids {
		if bid.Code == newCode && (bid.ExpiryDatetime == nil || !deadline.Equal(*bid.ExpiryDatetime) || intv(bid.ExpiryInMin) != 15) {
			t.Fatalf("new bid should use the bid window capped at the request deadline: %+v", bid)
		}
	}
	if !strings.HasPrefix(deref(updated.History[0].Text), "Bid sent to ") ||
		!strings.HasPrefix(deref(updated.History[1].Text), "Request rebroadcast at priority 1") {
		t.Fatal("expected both the new bid and rebroadcast in history")
	}
	if _, err := f.pool.Exec(t.Context(), "UPDATE booking_requests SET expiry_datetime = now() - interval '1 second' WHERE code = $1", r.Code); err != nil {
		t.Fatal(err)
	}
	_, err := f.svc.Rebroadcast(f.dispatch(), r.Code)
	wantCode(t, err, "BID_EXPIRED")
	if _, err := f.svc.Cancel(f.dispatch(), r.Code, ""); err != nil {
		t.Fatal(err)
	}
	_, err = f.svc.Rebroadcast(f.dispatch(), r.Code)
	wantCode(t, err, "REQUEST_CLOSED")
}

// TestDeclineEscalates: a vendor declines its pending bid. While someone at the same priority can still
// answer nothing moves; once nobody can, the next priority is asked at once, without waiting for expiry.
func TestDeclineEscalates(t *testing.T) {
	f := newFixture(t, Config{})
	ctx := context.Background()
	for _, row := range []struct{ carrier, priority int }{{0, 1}, {1, 1}, {2, 2}} {
		if _, err := f.pool.Exec(ctx, `INSERT INTO bid_priorities (origin_branch_code, destination_branch_code, vehicle_type_code, carrier_code, priority, is_active)
			VALUES ($1, $2, $3, $4, $5, true)`, f.origin, f.dest, f.truck, f.carriers[row.carrier], row.priority); err != nil {
			t.Fatal(err)
		}
	}
	r := f.create(ApprovalManual)
	decline := func(vendor int, bid string) (BidActionResult, error) {
		return f.svc.Accept(f.vendor(vendor), bid, StatusInput{Status: "REJECTED", Remarks: "No truck free that day"})
	}

	// A rate is refused, and a vendor cannot decline another carrier's bid.
	if _, err := f.svc.Accept(f.vendor(0), f.bidFor(r, 0), StatusInput{Status: "REJECTED", Rate: rt("100")}); err == nil {
		t.Fatal("declining with a rate must be refused")
	}
	if _, err := decline(1, f.bidFor(r, 0)); err == nil {
		t.Fatal("a vendor must not decline another carrier's bid")
	}

	out, err := decline(0, f.bidFor(r, 0))
	if err != nil {
		t.Fatal(err)
	}
	if deref(out.Bid.StatusCode) != BBRejected {
		t.Fatalf("declined bid must be BB_REJECTED, got %s", deref(out.Bid.StatusCode))
	}
	if got := f.reload(r.Code); len(got.Bids) != 2 || intv(got.CurrentPriority) != 1 {
		t.Fatal("the other priority 1 vendor can still answer, so nothing may escalate")
	}
	if _, err := decline(0, f.bidFor(r, 0)); err == nil {
		t.Fatal("a declined bid cannot be declined again")
	}

	if _, err := decline(1, f.bidFor(f.reload(r.Code), 1)); err != nil {
		t.Fatal(err)
	}
	got := f.reload(r.Code)
	if len(got.Bids) != 3 || intv(got.CurrentPriority) != 2 || deref(got.StatusCode) != BRPendingBID {
		t.Fatalf("both priority 1 vendors declined: want priority 2 asked at once, got %d bids at priority %d", len(got.Bids), intv(got.CurrentPriority))
	}
	found := false
	for _, h := range got.History {
		if h.Remarks != nil && *h.Remarks == "No truck free that day" {
			found = true
		}
	}
	if !found {
		t.Fatal("the decline reason must be in the history")
	}

	// The last vendor declines: no priority is left, so the request expires.
	if _, err := decline(2, f.bidFor(got, 2)); err != nil {
		t.Fatal(err)
	}
	if got := f.reload(r.Code); deref(got.StatusCode) != BRExpired {
		t.Fatalf("no priority left: want BR_EXPIRED, got %s", deref(got.StatusCode))
	}

	// With an accepted bid on the request, a decline only closes that bid.
	r2 := f.create(ApprovalManual)
	if _, err := f.accept(r2, 0, 40000); err != nil {
		t.Fatal(err)
	}
	if _, err := decline(1, f.bidFor(f.reload(r2.Code), 1)); err != nil {
		t.Fatal(err)
	}
	if got := f.reload(r2.Code); deref(got.StatusCode) != BRPendingApproval || len(got.Bids) != 2 {
		t.Fatalf("request with an accepted bid must stay pending approval with no new bids, got %s with %d bids", deref(got.StatusCode), len(got.Bids))
	}
}

// TestCarrierTypesAndBranchesLimitBids: a carrier listing vehicle types or branches only gets bids for those;
// an empty list is no limit.
func TestCarrierTypesAndBranchesLimitBids(t *testing.T) {
	f := newFixture(t, Config{})
	ctx := context.Background()
	exec := func(q string, args ...any) {
		if _, err := f.pool.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	// Carrier 0: no limits. Carrier 1: serves only the destination branch, not the origin.
	// Carrier 2: lists only the reefer type, although it owns a truck too.
	exec("UPDATE carriers SET vehicle_type_codes = '{}', branch_codes = '{}' WHERE code = $1", f.carriers[0])
	exec("UPDATE carriers SET branch_codes = ARRAY[$2] WHERE code = $1", f.carriers[1], f.dest)
	exec("UPDATE carriers SET vehicle_type_codes = ARRAY[$2] WHERE code = $1", f.carriers[2], f.reefer)
	r := f.create(ApprovalManual)
	got := map[string]bool{}
	for _, b := range r.Bids {
		got[deref(b.VendorCode)] = true
	}
	if !got[f.carriers[0]] || got[f.carriers[1]] || got[f.carriers[2]] || len(r.Bids) != 1 {
		t.Fatalf("only the carrier without limits may get a bid, got %d bids", len(r.Bids))
	}
	// Listing the origin branch (and the truck type) makes carriers 1 and 2 eligible again.
	exec("UPDATE carriers SET branch_codes = ARRAY[$2, $3] WHERE code = $1", f.carriers[1], f.dest, f.origin)
	exec("UPDATE carriers SET vehicle_type_codes = ARRAY[$2, $3] WHERE code = $1", f.carriers[2], f.reefer, f.truck)
	if r := f.create(ApprovalManual); len(r.Bids) != 3 {
		t.Fatalf("all three carriers serve the request now, got %d bids", len(r.Bids))
	}
	// The same limits apply on a lane with priorities.
	exec(`INSERT INTO bid_priorities (origin_branch_code, destination_branch_code, vehicle_type_code, carrier_code, priority, is_active)
		VALUES ($1, $2, $3, $4, 1, true), ($1, $2, $3, $5, 1, true)`, f.origin, f.dest, f.truck, f.carriers[0], f.carriers[1])
	exec("UPDATE carriers SET branch_codes = ARRAY[$2] WHERE code = $1", f.carriers[1], f.dest)
	if r := f.create(ApprovalManual); len(r.Bids) != 1 || deref(r.Bids[0].VendorCode) != f.carriers[0] {
		t.Fatalf("priority 1 without the carrier that does not serve the origin: want 1 bid, got %d", len(r.Bids))
	}
}

func rt(s string) *money.Rate { r := money.MustRate(s); return &r }

func rtf(v float64) *money.Rate { return rt(strconv.FormatFloat(v, 'f', 2, 64)) }

func TestUpdateRequest(t *testing.T) {
	f := newFixture(t, Config{})
	ctx := context.Background()
	r := f.create(ApprovalManual)
	pickup := time.Now().Add(30 * time.Hour).Truncate(time.Minute)
	delivery := pickup.Add(8 * time.Hour)
	lowest := ApprovalAutoLowestRate
	got, err := f.svc.UpdateRequest(f.dispatch(), r.Code, UpdateRequestInput{AppointmentTime: &pickup, DeliveryTime: &delivery, BaseRate: rt("39500"), ApprovalMode: &lowest, Version: r.Version})
	if err != nil {
		t.Fatal(err)
	}
	if !got.AppointmentTime.Equal(pickup) || !got.DeliveryTime.Equal(delivery) || !rateOf(got.BaseRate).Equal(rateOf(rt("39500"))) || deref(got.ApprovalMode) != lowest || *got.Version != *r.Version+1 {
		t.Fatalf("terms not updated: %+v", got)
	}
	if deref(got.StatusCode) != BRPendingBID || len(got.Bids) != 3 {
		t.Fatalf("status or bids changed: %s, %d bids", deref(got.StatusCode), len(got.Bids))
	}
	hist, err := f.svc.History(ctx, r.Code)
	if err != nil {
		t.Fatal(err)
	}
	want := "Request edited: pickup time, delivery time, base rate ₹42,000 → ₹39,500, approval manual approval → auto approve lowest rate"
	found := false
	for _, h := range hist {
		found = found || deref(h.Text) == want
	}
	if !found {
		t.Fatalf("history line %q missing: %+v", want, hist)
	}
	// Carriers already asked read the new terms on their bid.
	b, err := f.svc.GetBid(f.vendor(0), f.bidFor(got, 0))
	if err != nil || b.Request == nil || !rateOf(b.Request.BaseRate).Equal(rateOf(rt("39500"))) {
		t.Fatalf("vendor view: %v %+v", err, b.Request)
	}

	// The version read before the edit is now stale; nothing to change and bad values are refused.
	_, err = f.svc.UpdateRequest(f.dispatch(), r.Code, UpdateRequestInput{BaseRate: rt("38000"), Version: r.Version})
	wantCode(t, err, "STALE_VERSION")
	_, err = f.svc.UpdateRequest(f.dispatch(), r.Code, UpdateRequestInput{BaseRate: rt("39500"), Version: got.Version})
	wantCode(t, err, "VALIDATION_ERROR")
	early := pickup.Add(-time.Hour)
	_, err = f.svc.UpdateRequest(f.dispatch(), r.Code, UpdateRequestInput{DeliveryTime: &early, Version: got.Version})
	wantCode(t, err, "VALIDATION_ERROR")
	_, err = f.svc.UpdateRequest(f.dispatch(), r.Code, UpdateRequestInput{BaseRate: rt("38000")})
	wantCode(t, err, "VALIDATION_ERROR")

	// A dispatcher of another branch cannot see it, so cannot edit it.
	var other string
	if err := f.pool.QueryRow(ctx, `INSERT INTO users (email, password_hash, full_name, role, username, is_active) VALUES ($1, 'x', 'Other', $2, $3, true) RETURNING code`,
		"other@"+f.tag+".invalid", rbac.RoleDispatcher, "other-"+f.tag).Scan(&other); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, "INSERT INTO user_branches (user_code, branch_code, is_default) VALUES ($1, $2, true)", other, f.dest); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = f.pool.Exec(context.Background(), "DELETE FROM user_branches WHERE user_code = $1", other)
	})
	_, err = f.svc.UpdateRequest(f.as(other, rbac.RoleDispatcher), r.Code, UpdateRequestInput{BaseRate: rt("38000"), Version: got.Version})
	wantCode(t, err, "NOT_FOUND")

	// Once a carrier accepts, the terms are fixed.
	if _, err := f.accept(got, 0, 39000); err != nil {
		t.Fatal(err)
	}
	now := f.reload(r.Code)
	_, err = f.svc.UpdateRequest(f.dispatch(), r.Code, UpdateRequestInput{BaseRate: rt("38000"), Version: now.Version})
	wantCode(t, err, "INVALID_TRANSITION")
}
