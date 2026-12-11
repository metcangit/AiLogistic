// Command seed-demo loads the Booking Bid demo: branches, vehicle types, carriers with vehicles and
// drivers, demo accounts, and booking requests in every status (made through the real booking service).
// It is safe to run again. DEMO_RESET=true first removes all booking requests, bids and history, and puts the
// offer allocation settings (criteria, broadcast mode, allocation rules) and booking types back as the demo script expects.
package main

import (
	"context"
	"errors"
	"fmt"
	"logistics/internal/shared/money"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"logistics/internal/config"
	"logistics/internal/database"
	"logistics/internal/middleware"
	"logistics/internal/modules/auth"
	"logistics/internal/modules/bidpriorities"
	"logistics/internal/modules/bookings"
	"logistics/internal/modules/fleet"
	"logistics/internal/modules/locations"
	"logistics/internal/modules/users"
	"logistics/internal/rbac"
	"logistics/internal/shared/basemodel"
	apperrors "logistics/internal/shared/errors"
	"logistics/internal/shared/logging"
)

func main() { os.Exit(run()) }

func run() int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	logger := logging.NewJSON(os.Stdout)
	if err := seed(ctx); err != nil {
		logger.Error("demo seed failed", "error", err)
		return 1
	}
	logger.Info("demo seed finished")
	return 0
}

type carrierSeed struct {
	name, contact, phone, login string
	vehicles                    [][2]string // registration, vehicle type name
	drivers                     []string
}

var (
	branchSeeds = [][3]string{ // branch, city, state
		{"Delhi Hub", "Delhi", "Delhi"}, {"Jaipur Depot", "Jaipur", "Rajasthan"}, {"Mumbai Hub", "Mumbai", "Maharashtra"},
		{"Pune Hub", "Pune", "Maharashtra"}, {"Bengaluru Hub", "Bengaluru", "Karnataka"}, {"Chennai Hub", "Chennai", "Tamil Nadu"},
		{"Hyderabad Hub", "Hyderabad", "Telangana"}, {"Ahmedabad Depot", "Ahmedabad", "Gujarat"},
	}
	vehicleTypeSeeds = []string{"Tempo 14 ft", "Truck 20 ft", "Truck 32 ft MXL", "Reefer 20 ft"}
	carrierSeeds     = []carrierSeed{
		{"Northline Carriers", "Harpreet Gill", "+91 98110 20001", "northline", [][2]string{{"DL 1L AB 4821", "Tempo 14 ft"}, {"HR 55 AC 7712", "Truck 20 ft"}}, []string{"Ramesh Yadav", "Sunil Verma"}},
		{"Sagar Roadlines", "Mahendra Sagar", "+91 94140 30002", "sagar", [][2]string{{"RJ 14 GB 3390", "Tempo 14 ft"}, {"RJ 14 GC 8841", "Truck 20 ft"}, {"RJ 14 GD 1207", "Truck 32 ft MXL"}}, []string{"Mahipal Singh", "Dilip Meena"}},
		{"BlueAxle Transport", "Kiran Shetty", "+91 98450 40003", "blueaxle", [][2]string{{"KA 01 AF 5520", "Truck 20 ft"}, {"KA 01 AG 6634", "Truck 32 ft MXL"}}, []string{"Arun Kumar", "Prakash Gowda"}},
		{"Kaveri Freight", "Lakshmi Narayanan", "+91 94440 50004", "kaveri", [][2]string{{"TN 09 BK 1180", "Tempo 14 ft"}, {"TN 09 BL 9921", "Truck 20 ft"}}, []string{"Senthil Raj", "Murugan S"}},
		{"Metro Haul", "Farhan Qureshi", "+91 98200 60005", "metrohaul", [][2]string{{"MH 04 KL 2210", "Reefer 20 ft"}, {"MH 04 KM 3318", "Truck 32 ft MXL"}}, []string{"Vijay Patil", "Imran Shaikh"}},
	}
	// Approximate locations of the demo branches (city logistics areas).
	branchCoordinates = map[string][2]float64{
		"Delhi Hub": {28.531900, 77.271300}, "Jaipur Depot": {26.912400, 75.787300}, "Mumbai Hub": {19.113600, 72.869700},
		"Pune Hub": {18.520400, 73.856700}, "Bengaluru Hub": {12.971600, 77.594600}, "Chennai Hub": {13.082700, 80.270700},
		"Hyderabad Hub": {17.385000, 78.486700}, "Ahmedabad Depot": {23.022500, 72.571400},
	}
	customerSeeds = []string{"Aarav Retail", "Meridian Foods", "Orchid Pharma"}
	// Bid priorities on two demo lanes: carriers with priority 1 are asked first, then 2, and so on.
	// Lanes without rows (the other demo requests) still go to every carrier with the vehicle type.
	prioritySeeds = []struct {
		from, to, vehicleType string
		carriers              [][]string // carriers[i] get priority i+1
	}{
		{"Mumbai Hub", "Pune Hub", "Truck 20 ft", [][]string{{"Northline Carriers", "BlueAxle Transport"}, {"Kaveri Freight"}, {"Sagar Roadlines"}}},
		{"Delhi Hub", "Jaipur Depot", "Tempo 14 ft", [][]string{{"Sagar Roadlines"}, {"Northline Carriers", "Kaveri Freight"}}},
	}
	// Branch contacts shown on the Branches pages.
	branchContacts = map[string][2]string{
		"Delhi Hub": {"Rohit Malhotra", "+91 98100 11001"}, "Jaipur Depot": {"Neha Rathore", "+91 94140 11002"},
		"Mumbai Hub": {"Sameer Kulkarni", "+91 98200 11003"}, "Pune Hub": {"Aditi Joshi", "+91 98220 11004"},
		"Bengaluru Hub": {"Kavya Rao", "+91 98450 11005"}, "Chennai Hub": {"Arvind Iyer", "+91 94440 11006"},
		"Hyderabad Hub": {"Sanjana Reddy", "+91 98490 11007"}, "Ahmedabad Depot": {"Hardik Patel", "+91 98250 11008"},
	}
	// Home city and branches for each demo account; the first branch is the default.
	homeSeeds = map[string]struct {
		city     string
		branches []string
	}{
		"a.kapoor":  {"Mumbai", []string{"Mumbai Hub", "Pune Hub", "Delhi Hub"}},
		"customer1": {"Pune", []string{"Pune Hub"}}, "customer2": {"Mumbai", []string{"Mumbai Hub"}}, "customer3": {"Hyderabad", []string{"Hyderabad Hub"}},
		"northline": {"Delhi", []string{"Delhi Hub"}}, "sagar": {"Jaipur", []string{"Jaipur Depot"}}, "blueaxle": {"Bengaluru", []string{"Bengaluru Hub"}},
		"kaveri": {"Chennai", []string{"Chennai Hub"}}, "metrohaul": {"Mumbai", []string{"Mumbai Hub"}},
	}
)

func seed(ctx context.Context) error {
	url := os.Getenv("DATABASE_URL")
	password := os.Getenv("DEMO_PASSWORD")
	if strings.TrimSpace(url) == "" {
		return errors.New("DATABASE_URL is required")
	}
	if len(password) < 10 {
		return errors.New("DEMO_PASSWORD (at least 10 characters) is required: every demo account uses it")
	}
	cfg, err := config.Load()
	bid := config.BidConfig{BidMode: "ACCEPT_WITH_RATE", MaxBidResponses: 3, RequestExpiryMin: 60, BidExpiryMin: 15, VehicleInfoHours: 6}
	if err == nil {
		bid = cfg.Bid
	}
	pool, err := database.Open(ctx, url)
	if err != nil {
		return errors.New("PostgreSQL startup check failed")
	}
	defer pool.Close()
	sys := basemodel.WithActor(ctx, basemodel.SystemUsername)

	if os.Getenv("DEMO_RESET") == "true" {
		if _, err := pool.Exec(ctx, `DELETE FROM booking_bid_responses; DELETE FROM booking_histories; DELETE FROM booking_change_requests;
			DELETE FROM booking_bids; DELETE FROM booking_requests; DELETE FROM idempotency_keys; DELETE FROM booking_bid_allocations;`); err != nil {
			return fmt.Errorf("reset booking data: %w", err)
		}
		// Settings a practice run may have changed go back to the script's starting point (Settings → Offer allocation,
		// part 9's Fixed contract booking type). A "one at a time" criteria left on would also stop the seeding below.
		if _, err := pool.Exec(ctx, `
			DELETE FROM bid_allocation_criteria WHERE criteria_type NOT IN ('LANE_MATCH', 'PRIORITY_ORDER');
			UPDATE bid_allocation_criteria SET is_active = true, updated_by = 'system', updated_at = now()
				WHERE criteria_type IN ('LANE_MATCH', 'PRIORITY_ORDER') AND is_active IS NOT TRUE;
			UPDATE bid_allocation_criteria SET broadcast_mode = 'TIER_BY_TIER', tier_wait_minutes = NULL, updated_by = 'system', updated_at = now()
				WHERE criteria_type = 'PRIORITY_ORDER' AND (broadcast_mode IS DISTINCT FROM 'TIER_BY_TIER' OR tier_wait_minutes IS NOT NULL);
			DELETE FROM bid_allocation_rules WHERE code NOT IN ('BAR-000001', 'BAR-000002', 'BAR-000003');
			UPDATE bid_allocation_rules SET is_default = false WHERE is_default IS TRUE;
			UPDATE bid_allocation_rules r SET name = v.name, strategy = v.strategy, is_default = (r.code = 'BAR-000001'), is_active = true,
				min_accepted_bids = 1, rate_ceiling_percent = NULL, require_remarks_on_override = false, fallback_to_next_ranked = false,
				vehicle_type_code = NULL, origin_branch_code = NULL, destination_branch_code = NULL, customer_code = NULL, priority = 1,
				updated_by = 'system', updated_at = now()
				FROM (VALUES ('BAR-000001', 'Manual approval', 'MANUAL'), ('BAR-000002', 'First accepted offer', 'FIRST_ACCEPT'),
					('BAR-000003', 'Lowest rate', 'LOWEST_RATE')) AS v(code, name, strategy)
				WHERE r.code = v.code;
			DELETE FROM booking_types WHERE lower(name) = 'fixed contract';`); err != nil {
			return fmt.Errorf("reset allocation settings: %w", err)
		}
	}

	// Branches, their cities and contacts.
	branch, cityCode := map[string]string{}, map[string]string{}
	for _, b := range branchSeeds {
		var city string
		err := pool.QueryRow(sys, `INSERT INTO cities (name, state, created_by, updated_by) VALUES ($1, $2, 'system', 'system')
			ON CONFLICT (lower(name), lower(state)) DO UPDATE SET name = EXCLUDED.name RETURNING code`, b[1], b[2]).Scan(&city)
		if err != nil {
			return fmt.Errorf("seed city %s: %w", b[1], err)
		}
		code, err := findOrInsert(sys, pool, "SELECT code FROM branches WHERE lower(name) = lower($1)", []any{b[0]},
			`INSERT INTO branches (name, city_code, created_by, updated_by) VALUES ($1, $2, 'system', 'system') RETURNING code`, []any{b[0], city})
		if err != nil {
			return fmt.Errorf("seed branch %s: %w", b[0], err)
		}
		branch[b[0]] = code
		cityCode[b[1]] = city
		if c, ok := branchContacts[b[0]]; ok {
			// Fill the contact only where none is set, so edits made in the app are kept.
			if _, err := pool.Exec(sys, `UPDATE branches SET contact_name = $2, contact_phone = $3, updated_by = 'system', updated_at = now()
				WHERE code = $1 AND contact_name IS NULL AND contact_phone IS NULL`, code, c[0], c[1]); err != nil {
				return fmt.Errorf("seed branch contact %s: %w", b[0], err)
			}
		}
		if ll, ok := branchCoordinates[b[0]]; ok {
			// Only where none is set, like the contact.
			if _, err := pool.Exec(sys, `UPDATE branches SET latitude = $2, longitude = $3
				WHERE code = $1 AND latitude IS NULL AND longitude IS NULL`, code, ll[0], ll[1]); err != nil {
				return fmt.Errorf("seed branch location %s: %w", b[0], err)
			}
		}
	}

	fleetSvc := fleet.NewService(fleet.NewRepository(pool))
	vtype := map[string]string{}
	for _, name := range vehicleTypeSeeds {
		code, err := findOrInsert(sys, pool, "SELECT code FROM vehicle_types WHERE lower(name) = lower($1)", []any{name},
			"INSERT INTO vehicle_types (name, created_by, updated_by) VALUES ($1, 'system', 'system') RETURNING code", []any{name})
		if err != nil {
			return fmt.Errorf("seed vehicle type %s: %w", name, err)
		}
		vtype[name] = code
	}

	userRepo := users.NewRepository(pool, auth.NewRepository(pool))
	userSvc := users.NewService(userRepo, fleetSvc)
	// carrier is the vendor's carrier code; other roles pass nil.
	account := func(email, username, name, role string, carrier *string) (users.User, error) {
		if u, err := userRepo.GetByEmail(ctx, email); err == nil {
			return u, nil
		}
		u, err := userSvc.Create(sys, users.CreateUserInput{Email: email, Username: username, Password: password, FullName: name, Role: role, CarrierCode: carrier})
		if errors.Is(err, apperrors.ErrConflict) {
			return userRepo.GetByEmail(ctx, email)
		}
		return u, err
	}

	if _, err := account("dispatcher@demo.ailogistic.in", "a.kapoor", "Anika Kapoor", rbac.RoleDispatcher, nil); err != nil {
		return fmt.Errorf("seed dispatcher: %w", err)
	}
	customer := map[string]string{}
	for i, name := range customerSeeds {
		u, err := account(fmt.Sprintf("customer%d@demo.ailogistic.in", i+1), fmt.Sprintf("customer%d", i+1), name, rbac.RoleCustomer, nil)
		if err != nil {
			return fmt.Errorf("seed customer %s: %w", name, err)
		}
		customer[name] = u.Code
	}

	carrier, vendor := map[string]string{}, map[string]users.User{}
	vehicle, driver := map[string]string{}, map[string]string{}
	for _, c := range carrierSeeds {
		code, err := findOrInsert(sys, pool, "SELECT code FROM carriers WHERE lower(name) = lower($1)", []any{c.name},
			`INSERT INTO carriers (name, contact_name, contact_phone, created_by, updated_by) VALUES ($1, $2, $3, 'system', 'system') RETURNING code`,
			[]any{c.name, c.contact, c.phone})
		if err != nil {
			return fmt.Errorf("seed carrier %s: %w", c.name, err)
		}
		carrier[c.name] = code
		for _, v := range c.vehicles {
			vc, err := findOrInsert(sys, pool, "SELECT code FROM vehicles WHERE upper(registration_number) = upper($1)", []any{v[0]},
				`INSERT INTO vehicles (registration_number, vehicle_type_code, carrier_code, created_by, updated_by) VALUES ($1, $2, $3, 'system', 'system') RETURNING code`,
				[]any{v[0], vtype[v[1]], code})
			if err != nil {
				return fmt.Errorf("seed vehicle %s: %w", v[0], err)
			}
			vehicle[v[0]] = vc
		}
		// Drivers are user accounts with role driver and the carrier they drive for (CLAUDE.md).
		for _, d := range c.drivers {
			login := strings.ReplaceAll(strings.ToLower(d), " ", ".")
			u, err := account(login+"@demo.ailogistic.in", login, d, rbac.RoleDriver, &code)
			if err != nil {
				return fmt.Errorf("seed driver %s: %w", d, err)
			}
			driver[d] = u.Code
		}
		// A vendor account is created with its carrier (CLAUDE.md: vendors need an active carrier_code).
		u, err := account(c.login+"@demo.ailogistic.in", c.login, c.name, rbac.RoleVendor, &code)
		if err != nil {
			return fmt.Errorf("seed vendor account %s: %w", c.login, err)
		}
		vendor[c.name] = u
	}

	// Bid priorities; rows that already exist are left as they are, so changes made in the app are kept.
	for _, p := range prioritySeeds {
		for i, group := range p.carriers {
			for _, name := range group {
				if _, err := pool.Exec(sys, `INSERT INTO bid_priorities (origin_branch_code, destination_branch_code, vehicle_type_code, carrier_code,
					priority, created_by, updated_by) VALUES ($1, $2, $3, $4, $5, 'system', 'system')
					ON CONFLICT (origin_branch_code, destination_branch_code, vehicle_type_code, carrier_code) DO NOTHING`,
					branch[p.from], branch[p.to], vtype[p.vehicleType], carrier[name], i+1); err != nil {
					return fmt.Errorf("seed bid priority %s -> %s %s: %w", p.from, p.to, name, err)
				}
			}
		}
	}

	// Booking requests in every status, made the way the app makes them.
	var existing int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM booking_requests").Scan(&existing); err != nil {
		return err
	}
	if existing > 0 {
		return nil
	}
	svc := bookings.NewService(bookings.NewRepository(pool), fleetSvc, locations.NewService(locations.NewRepository(pool)), bidpriorities.NewService(bidpriorities.NewRepository(pool)), bookings.Config{
		BidMode: bid.BidMode, MaxBidResponses: bid.MaxBidResponses, RequestExpiryMin: bid.RequestExpiryMin, BidExpiryMin: bid.BidExpiryMin, VehicleInfoHours: bid.VehicleInfoHours,
	})
	as := func(u users.User) context.Context {
		return middleware.WithAuthUser(ctx, middleware.AuthUser{Code: u.Code, Username: u.Username, Role: u.Role})
	}
	// Give each demo account a home city and branches, so user and account pages are complete.
	for username, home := range homeSeeds {
		var userCode string
		if err := pool.QueryRow(sys, "SELECT code FROM users WHERE username = $1", username).Scan(&userCode); err != nil {
			return fmt.Errorf("find %s for home branches: %w", username, err)
		}
		if _, err := pool.Exec(sys, `UPDATE users SET branch_code = $2, updated_by = 'system', updated_at = now()
			WHERE code = $1 AND branch_code IS NULL`, userCode, branch[home.branches[0]]); err != nil {
			return fmt.Errorf("seed home branch for %s: %w", username, err)
		}
		for i, name := range home.branches {
			// The first branch becomes the default unless the account already has one.
			if _, err := pool.Exec(sys, `INSERT INTO user_branches (user_code, branch_code, is_default, created_by, updated_by)
				SELECT $1, $2, $3 AND NOT EXISTS (SELECT 1 FROM user_branches WHERE user_code = $1 AND is_default), 'system', 'system'
				ON CONFLICT (user_code, branch_code) DO NOTHING`, userCode, branch[name], i == 0); err != nil {
				return fmt.Errorf("seed branch %s for %s: %w", name, username, err)
			}
		}
	}

	// The demo seeder creates examples across branches as a system action.
	disp := sys
	now := time.Now().UTC()
	rupees := func(v float64) *money.Rate { r := money.MustRate(strconv.FormatFloat(v, 'f', 2, 64)); return &r }
	create := func(from, to, vt, cust string, rate float64, inHours, window int, mode string) (bookings.BookingRequest, error) {
		return svc.CreateRequest(disp, bookings.CreateRequestInput{
			OriginBranchCode: branch[from], DestinationBranchCode: branch[to], CustomerCode: customer[cust], VehicleTypeCode: vtype[vt],
			AppointmentTime: now.Add(time.Duration(inHours) * time.Hour), DeliveryTime: now.Add(time.Duration(inHours+10) * time.Hour),
			BaseRate: rupees(rate), ApprovalMode: mode, ExpiryInMin: window * 60,
			// Demo bids stay open as long as the request, so the demo data does not expire 15 minutes after setup.
			BidExpiryInMin: window * 60,
		})
	}
	bidOf := func(r bookings.BookingRequest, carrierName string) string {
		for _, b := range r.Bids {
			if b.VendorCode != nil && *b.VendorCode == carrier[carrierName] {
				return b.Code
			}
		}
		return ""
	}
	accept := func(r bookings.BookingRequest, carrierName string, rate float64) error {
		in := bookings.StatusInput{Status: "ACCEPTED"}
		if bid.BidMode == bookings.ModeAcceptWithRate {
			in.Rate = rupees(rate)
		}
		_, err := svc.Accept(as(vendor[carrierName]), bidOf(r, carrierName), in)
		return err
	}
	step := func(err error, what string) error {
		if err != nil {
			return fmt.Errorf("demo request %s: %w", what, err)
		}
		return nil
	}

	// Cancelled.
	r, err := create("Delhi Hub", "Ahmedabad Depot", "Truck 32 ft MXL", "Orchid Pharma", 88000, 40, 4, bookings.ApprovalManual)
	if e := step(err, "to cancel"); e != nil {
		return e
	}
	if _, err := svc.Cancel(disp, r.Code, "Customer withdrew the order"); err != nil {
		return step(err, "cancel")
	}
	// Will expire: bidding window already passed, nobody accepted. "Run expiry job now" closes it.
	r, err = create("Pune Hub", "Mumbai Hub", "Tempo 14 ft", "Aarav Retail", 14500, 20, 1, bookings.ApprovalManual)
	if e := step(err, "to expire"); e != nil {
		return e
	}
	if _, err := pool.Exec(ctx, "UPDATE booking_requests SET expiry_datetime = now() - interval '5 minutes' WHERE code = $1", r.Code); err != nil {
		return err
	}
	// Confirmed.
	r, err = create("Hyderabad Hub", "Bengaluru Hub", "Truck 20 ft", "Meridian Foods", 42000, 8, 4, bookings.ApprovalManual)
	if e := step(err, "to confirm"); e != nil {
		return e
	}
	if err := accept(r, "BlueAxle Transport", 39800); err != nil {
		return step(err, "accept")
	}
	if _, err := svc.Approve(disp, bidOf(r, "BlueAxle Transport"), "Lowest rate"); err != nil {
		return step(err, "approve")
	}
	if _, err := svc.SubmitVehicleDetails(as(vendor["BlueAxle Transport"]), bidOf(r, "BlueAxle Transport"),
		bookings.VehicleDetailsInput{VehicleCode: vehicle["KA 01 AF 5520"], DriverCode: driver["Arun Kumar"], HelperDriverCode: ptr(driver["Prakash Gowda"])}); err != nil {
		return step(err, "vehicle details")
	}
	// Vehicle info pending.
	r, err = create("Bengaluru Hub", "Chennai Hub", "Truck 32 ft MXL", "Aarav Retail", 65000, 14, 4, bookings.ApprovalManual)
	if e := step(err, "vehicle info"); e != nil {
		return e
	}
	if err := accept(r, "Sagar Roadlines", 61500); err != nil {
		return step(err, "accept")
	}
	if err := accept(r, "BlueAxle Transport", 63000); err != nil {
		return step(err, "accept")
	}
	if _, err := svc.Approve(disp, bidOf(r, "Sagar Roadlines"), ""); err != nil {
		return step(err, "approve")
	}
	// Pending approval, two ranked bids.
	r, err = create("Mumbai Hub", "Pune Hub", "Truck 20 ft", "Meridian Foods", 42000, 26, 6, bookings.ApprovalManual)
	if e := step(err, "pending approval"); e != nil {
		return e
	}
	if err := accept(r, "Northline Carriers", 41000); err != nil {
		return step(err, "accept")
	}
	if err := accept(r, "BlueAxle Transport", 37800); err != nil {
		return step(err, "accept")
	}
	// Pending bid, nobody answered yet.
	_, err = create("Delhi Hub", "Jaipur Depot", "Tempo 14 ft", "Aarav Retail", 14500, 20, 4, bookings.ApprovalManual)
	return step(err, "pending bid")
}

func findOrInsert(ctx context.Context, pool *pgxpool.Pool, find string, findArgs []any, insert string, insertArgs []any) (string, error) {
	var code string
	err := pool.QueryRow(ctx, find, findArgs...).Scan(&code)
	if err == nil {
		return code, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}
	err = pool.QueryRow(ctx, insert, insertArgs...).Scan(&code)
	return code, err
}

func ptr[T any](v T) *T { return &v }
