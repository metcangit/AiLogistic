package bookings

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/shopspring/decimal"
	"logistics/internal/shared/money"
	"net/http"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"logistics/internal/middleware"
	"logistics/internal/modules/fleet"
	"logistics/internal/rbac"
	"logistics/internal/shared/basemodel"
	"logistics/internal/shared/codes"
)

// FleetPort is what the booking flow needs from the fleet module.
type FleetPort interface {
	VendorCarrierCode(ctx context.Context, userCode string) (string, error)
	EligibleCarrierCodes(ctx context.Context, vehicleTypeCode string) ([]string, error)
	ActiveVehicleType(ctx context.Context, code string) (bool, error)
	CheckVehicle(ctx context.Context, carrierCode, vehicleCode, vehicleTypeCode string) error
	CheckDriver(ctx context.Context, carrierCode, driverCode string) error
}

// BranchPort locks a branch for reading inside the caller's transaction.
type BranchPort interface {
	LockAssignmentBranch(ctx context.Context, code string) (bool, error)
}

type Service struct {
	repo     *Repository
	fleet    FleetPort
	branches BranchPort
	cfg      Config
	now      func() time.Time
}

func NewService(repo *Repository, fleetPort FleetPort, branches BranchPort, cfg Config) *Service {
	cfg.ApprovalModes = approvalModes
	if cfg.BidMode == ModeAcceptOnly {
		cfg.MaxBidResponses = 1
	}
	return &Service{repo: repo, fleet: fleetPort, branches: branches, cfg: cfg, now: func() time.Time { return time.Now().UTC() }}
}

func (s *Service) Config() Config { return s.cfg }

func (s *Service) Customers(ctx context.Context) ([]Customer, error) { return s.repo.customers(ctx) }

// ---- dispatcher: requests ----

func (s *Service) CreateRequest(ctx context.Context, in CreateRequestInput) (BookingRequest, error) {
	actor := basemodel.Actor(ctx)
	fields := map[string]any{}
	if !codes.Validate(codes.BRN, in.OriginBranchCode) {
		fields["originBranchCode"] = "choose an origin branch"
	}
	if !codes.Validate(codes.BRN, in.DestinationBranchCode) {
		fields["destinationBranchCode"] = "choose a destination branch"
	} else if in.DestinationBranchCode == in.OriginBranchCode {
		fields["destinationBranchCode"] = "must differ from the origin branch"
	}
	if !codes.Validate(codes.USR, in.CustomerCode) {
		fields["customerCode"] = "choose a customer"
	}
	if !codes.Validate(codes.VTY, in.VehicleTypeCode) {
		fields["vehicleTypeCode"] = "choose a vehicle type"
	}
	now := s.now()
	if in.AppointmentTime.IsZero() || in.AppointmentTime.Before(now) {
		fields["appointmentTime"] = "must be in the future"
	}
	if in.DeliveryTime.IsZero() || !in.DeliveryTime.After(in.AppointmentTime) {
		fields["deliveryTime"] = "must be after the appointment time"
	}
	if in.BaseRate == nil || !in.BaseRate.Positive() {
		fields["baseRate"] = "must be above zero"
	}
	if in.ApprovalMode == "" {
		in.ApprovalMode = ApprovalManual
	}
	if !slices.Contains(approvalModes, in.ApprovalMode) {
		fields["approvalMode"] = "must be MANUAL, AUTO_FIRST_ACCEPT or AUTO_LOWEST_RATE"
	}
	if in.BidWindowHours == 0 {
		in.BidWindowHours = s.cfg.DefaultBidWindowHours
	}
	if in.BidWindowHours < 1 || in.BidWindowHours > 168 {
		fields["bidWindowHours"] = "must be between 1 and 168"
	}
	if len(in.AdditionalData) > 0 && string(in.AdditionalData) != "null" {
		var obj map[string]any
		if json.Unmarshal(in.AdditionalData, &obj) != nil {
			fields["additionalData"] = "must be a JSON object"
		}
	}
	if len(fields) > 0 {
		return BookingRequest{}, validation("Some fields need attention.", fields)
	}

	var code string
	err := s.repo.inTx(ctx, func(ctx context.Context) error {
		for _, f := range []struct{ key, code string }{{"originBranchCode", in.OriginBranchCode}, {"destinationBranchCode", in.DestinationBranchCode}} {
			active, err := s.branches.LockAssignmentBranch(ctx, f.code)
			if isNoRows(err) || (err == nil && !active) {
				return validation("Some fields need attention.", map[string]any{f.key: "must be an active branch"})
			}
			if err != nil {
				return err
			}
		}
		if ok, err := s.repo.activeCustomer(ctx, in.CustomerCode); err != nil || !ok {
			if err != nil {
				return err
			}
			return validation("Some fields need attention.", map[string]any{"customerCode": "must be an active customer account"})
		}
		if ok, err := s.fleet.ActiveVehicleType(ctx, in.VehicleTypeCode); err != nil || !ok {
			if err != nil {
				return err
			}
			return validation("Some fields need attention.", map[string]any{"vehicleTypeCode": "must be an active vehicle type"})
		}
		vendors, err := s.fleet.EligibleCarrierCodes(ctx, in.VehicleTypeCode)
		if err != nil {
			return err
		}
		if len(vendors) == 0 {
			return refused(http.StatusUnprocessableEntity, "NO_ELIGIBLE_VENDOR", "No carrier owns an active vehicle of this type, so nobody could bid.")
		}
		mode, maxResp, expires := s.cfg.BidMode, s.cfg.MaxBidResponses, now.Add(time.Duration(in.BidWindowHours)*time.Hour)
		status := BRPendingBID
		code, err = s.repo.insertRequest(ctx, request{
			OriginBranchCode: &in.OriginBranchCode, DestinationBranchCode: &in.DestinationBranchCode, CustomerCode: &in.CustomerCode,
			VehicleTypeCode: &in.VehicleTypeCode, AppointmentTime: ptrTime(in.AppointmentTime.UTC()), DeliveryTime: ptrTime(in.DeliveryTime.UTC()),
			BaseRate: in.BaseRate, BidMode: &mode, MaxBidResponses: &maxResp, ApprovalMode: &in.ApprovalMode, BidExpiresAt: &expires,
			StatusCode: &status, AdditionalData: in.AdditionalData,
		}, actor)
		if err != nil {
			return err
		}
		for _, v := range vendors {
			if _, err := s.repo.insertBid(ctx, code, v, actor); err != nil {
				return err
			}
		}
		return s.repo.addHistory(ctx, code, nil, BRPendingBID, fmt.Sprintf("Request created and broadcast to %d vendor%s", len(vendors), plural(len(vendors))), "", actor)
	})
	if err != nil {
		return BookingRequest{}, err
	}
	return s.GetRequest(ctx, code)
}

func (s *Service) GetRequest(ctx context.Context, code string) (BookingRequest, error) {
	if !codes.Validate(codes.BKR, code) {
		return BookingRequest{}, errNotFound
	}
	v, err := s.repo.requestView(ctx, code)
	if isNoRows(err) {
		return BookingRequest{}, errNotFound
	}
	if err != nil {
		return BookingRequest{}, err
	}
	if v.Bids, err = s.repo.bidViews(ctx, code, "", ""); err != nil {
		return BookingRequest{}, err
	}
	v.History, err = s.repo.history(ctx, code)
	return v, err
}

func (s *Service) ListRequests(ctx context.Context, f ListFilter) ([]BookingRequest, Page, error) {
	if f.Status != "" && !strings.HasPrefix(f.Status, "BR_") {
		return nil, Page{}, validation("status must be a booking request status", nil)
	}
	if f.StatusGroup != "" && f.StatusGroup != "OPEN" && f.StatusGroup != "CLOSED" {
		return nil, Page{}, validation("statusGroup must be OPEN or CLOSED", nil)
	}
	if f.Page < 1 {
		f.Page = 1
	}
	if f.PageSize < 1 {
		f.PageSize = 20
	}
	if f.PageSize > 200 {
		return nil, Page{}, validation("pageSize must be at most 200", nil)
	}
	list, total, err := s.repo.listRequests(ctx, f)
	return list, Page{Page: f.Page, PageSize: f.PageSize, Total: total}, err
}

func (s *Service) Summary(ctx context.Context) (map[string]int, error) { return s.repo.summary(ctx) }

func (s *Service) History(ctx context.Context, code string) ([]HistoryItem, error) {
	if _, err := s.GetRequest(ctx, code); err != nil {
		return nil, err
	}
	return s.repo.history(ctx, code)
}

func (s *Service) Cancel(ctx context.Context, code, remarks string) (BookingRequest, error) {
	actor := basemodel.Actor(ctx)
	remarks = strings.TrimSpace(remarks)
	if len(remarks) > 500 {
		return BookingRequest{}, validation("remarks must be at most 500 characters", nil)
	}
	err := s.repo.inTx(ctx, func(ctx context.Context) error {
		q, err := s.lockRequest(ctx, code)
		if err != nil {
			return err
		}
		if !canMoveRequest(deref(q.StatusCode), BRCancelled) {
			return invalidTransition(fmt.Sprintf("Request %s is %s and cannot be cancelled.", q.Code, deref(q.StatusCode)), deref(q.StatusCode))
		}
		bids, err := s.repo.bidsOfRequest(ctx, q.Code, true)
		if err != nil {
			return err
		}
		if err := s.repo.setRequestStatus(ctx, q.Code, BRCancelled, actor, nil); err != nil {
			return err
		}
		for _, b := range bids {
			if canMoveBid(deref(b.StatusCode), BBCancelled) {
				b.StatusCode = ptr(BBCancelled)
				if err := s.repo.saveBid(ctx, b, actor); err != nil {
					return err
				}
			}
		}
		text := "Cancelled by dispatcher"
		if remarks != "" {
			text += ": " + remarks
		}
		return s.repo.addHistory(ctx, q.Code, nil, BRCancelled, text, remarks, actor)
	})
	if err != nil {
		return BookingRequest{}, err
	}
	return s.GetRequest(ctx, code)
}

// ---- bids: reads ----

// ListBids is the vendor inbox (own bids only) or, for staff, the bids of one request.
func (s *Service) ListBids(ctx context.Context, requestCode, status string) ([]Bid, error) {
	user, _ := middleware.AuthUserFromContext(ctx)
	if staff(user.Role) {
		return s.repo.bidViews(ctx, requestCode, "", status)
	}
	carrier, err := s.vendorCarrier(ctx, user)
	if err != nil {
		return nil, err
	}
	list, err := s.repo.bidViews(ctx, requestCode, carrier, status)
	if err != nil {
		return nil, err
	}
	cache := map[string]*BookingRequest{}
	for i := range list {
		rc := deref(list[i].BookingRequestCode)
		if _, ok := cache[rc]; !ok {
			v, err := s.repo.requestView(ctx, rc)
			if err != nil {
				return nil, err
			}
			vendorSafe(&v)
			cache[rc] = &v
		}
		list[i].Request = cache[rc]
	}
	return list, nil
}

func (s *Service) GetBid(ctx context.Context, code string) (Bid, error) {
	b, err := s.visibleBid(ctx, code)
	if err != nil {
		return Bid{}, err
	}
	v, err := s.repo.requestView(ctx, deref(b.BookingRequestCode))
	if err != nil {
		return Bid{}, err
	}
	user, _ := middleware.AuthUserFromContext(ctx)
	if !staff(user.Role) {
		vendorSafe(&v)
	}
	b.Request = &v
	return b, nil
}

func (s *Service) Responses(ctx context.Context, code string) ([]BidResponse, error) {
	if _, err := s.visibleBid(ctx, code); err != nil {
		return nil, err
	}
	return s.repo.responses(ctx, code)
}

func (s *Service) visibleBid(ctx context.Context, code string) (Bid, error) {
	if !codes.Validate(codes.BID, code) {
		return Bid{}, errNotFound
	}
	b, err := s.repo.bidView(ctx, code)
	if isNoRows(err) {
		return Bid{}, errNotFound
	}
	if err != nil {
		return Bid{}, err
	}
	user, _ := middleware.AuthUserFromContext(ctx)
	if staff(user.Role) {
		return b, nil
	}
	carrier, err := s.vendorCarrier(ctx, user)
	if err != nil {
		return Bid{}, err
	}
	if deref(b.VendorCode) != carrier {
		return Bid{}, &Error{Status: http.StatusForbidden, Code: "FORBIDDEN", Message: "This bid belongs to another vendor."}
	}
	return b, nil
}

// ---- bids: vendor writes ----

// Accept is the vendor's Accept button (PATCH /booking-bids/{code}/status with status ACCEPTED).
func (s *Service) Accept(ctx context.Context, code string, in StatusInput) (BidActionResult, error) {
	switch in.Status {
	case "ACCEPTED":
	case "REJECTED":
		return BidActionResult{}, validation("Declining a bid is not available yet.", map[string]any{"status": "only ACCEPTED is allowed today"})
	default:
		return BidActionResult{}, validation("status must be ACCEPTED", map[string]any{"status": "must be ACCEPTED"})
	}
	user, _ := middleware.AuthUserFromContext(ctx)
	carrier, err := s.vendorCarrier(ctx, user)
	if err != nil {
		return BidActionResult{}, err
	}
	var result BidActionResult
	err = s.repo.inTx(ctx, func(ctx context.Context) error {
		q, b, err := s.lockBidForVendor(ctx, code, carrier)
		if err != nil {
			return err
		}
		if err := s.biddingOpen(q); err != nil {
			return err
		}
		if deref(b.StatusCode) != BBPending {
			return invalidTransition(fmt.Sprintf("Bid %s is %s and cannot be accepted.", b.Code, deref(b.StatusCode)), deref(b.StatusCode))
		}
		if in.Version != nil && b.Version != nil && *in.Version != *b.Version {
			return refused(http.StatusConflict, "STALE_VERSION", "This bid changed since you opened it. Reload and try again.")
		}
		now := s.now()
		rateMode := deref(q.BidMode) == ModeAcceptWithRate
		text := fmt.Sprintf("%s accepted", s.repo.carrierName(ctx, carrier))
		if rateMode {
			if in.Rate == nil || !in.Rate.Positive() {
				return refused(http.StatusUnprocessableEntity, "RATE_REQUIRED", "Enter a rate above zero to accept this request.")
			}
			if intv(b.ResponseCount) >= maxResponses(q) {
				return refused(http.StatusConflict, "RATE_UPDATE_LIMIT_REACHED", "You have used all rate updates for this bid.")
			}
			if err := s.repo.insertResponse(ctx, b.Code, intv(b.ResponseCount)+1, *in.Rate, user.Username); err != nil {
				return err
			}
			b.Rate, b.ResponseCount = in.Rate, ptr(intv(b.ResponseCount)+1)
			text += " at " + inr(*in.Rate)
		} else if in.Rate != nil {
			return refused(http.StatusUnprocessableEntity, "RATE_NOT_ALLOWED", "This request is accept-only. Accept without a rate.")
		}
		b.StatusCode, b.RespondedAt = ptr(BBAccepted), &now
		if err := s.repo.saveBid(ctx, b, user.Username); err != nil {
			return err
		}
		firstAccept := deref(q.StatusCode) == BRPendingBID
		if firstAccept {
			if err := s.repo.setRequestStatus(ctx, q.Code, BRPendingApproval, user.Username, nil); err != nil {
				return err
			}
			q.StatusCode = ptr(BRPendingApproval)
		}
		if err := s.rerank(ctx, q, b.Code); err != nil {
			return err
		}
		if err := s.repo.addHistory(ctx, q.Code, &b.Code, BBAccepted, text, "", user.Username); err != nil {
			return err
		}
		if firstAccept && deref(q.ApprovalMode) == ApprovalAutoFirstAccept {
			rejected, err := s.approveLocked(ctx, q, b.Code, basemodel.SystemUsername, "approved automatically as the first vendor to accept")
			if err != nil {
				return err
			}
			result.AutoApproved, result.RejectedBidCodes = true, rejected
		}
		return nil
	})
	if err != nil {
		return BidActionResult{}, err
	}
	return s.actionResult(ctx, code, result)
}

// UpdateRate changes the rate of an accepted bid and writes a response row.
func (s *Service) UpdateRate(ctx context.Context, code string, in RateInput) (BidActionResult, error) {
	if in.Rate == nil || !in.Rate.Positive() {
		return BidActionResult{}, refused(http.StatusUnprocessableEntity, "RATE_REQUIRED", "Enter a rate above zero.")
	}
	user, _ := middleware.AuthUserFromContext(ctx)
	carrier, err := s.vendorCarrier(ctx, user)
	if err != nil {
		return BidActionResult{}, err
	}
	err = s.repo.inTx(ctx, func(ctx context.Context) error {
		q, b, err := s.lockBidForVendor(ctx, code, carrier)
		if err != nil {
			return err
		}
		if err := s.biddingOpen(q); err != nil {
			return err
		}
		if deref(b.StatusCode) != BBAccepted {
			return invalidTransition(fmt.Sprintf("Bid %s is %s, so its rate cannot change.", b.Code, deref(b.StatusCode)), deref(b.StatusCode))
		}
		if deref(q.BidMode) != ModeAcceptWithRate {
			return refused(http.StatusUnprocessableEntity, "RATE_NOT_ALLOWED", "This request is accept-only, so there is no rate to change.")
		}
		if in.Version != nil && b.Version != nil && *in.Version != *b.Version {
			return refused(http.StatusConflict, "STALE_VERSION", "This bid changed since you opened it. Reload and try again.")
		}
		if intv(b.ResponseCount) >= maxResponses(q) {
			return refused(http.StatusConflict, "RATE_UPDATE_LIMIT_REACHED", "You have used all rate updates for this bid.")
		}
		if err := s.repo.insertResponse(ctx, b.Code, intv(b.ResponseCount)+1, *in.Rate, user.Username); err != nil {
			return err
		}
		now := s.now()
		b.Rate, b.ResponseCount, b.RespondedAt = in.Rate, ptr(intv(b.ResponseCount)+1), &now
		if err := s.repo.saveBid(ctx, b, user.Username); err != nil {
			return err
		}
		if err := s.rerank(ctx, q, b.Code); err != nil {
			return err
		}
		return s.repo.addHistory(ctx, q.Code, &b.Code, BBAccepted, fmt.Sprintf("%s updated rate to %s", s.repo.carrierName(ctx, carrier), inr(*in.Rate)), "", user.Username)
	})
	if err != nil {
		return BidActionResult{}, err
	}
	return s.actionResult(ctx, code, BidActionResult{})
}

// SubmitVehicleDetails confirms the booking with a vehicle and driver of the vendor's carrier.
func (s *Service) SubmitVehicleDetails(ctx context.Context, code string, in VehicleDetailsInput) (BidActionResult, error) {
	user, _ := middleware.AuthUserFromContext(ctx)
	carrier, err := s.vendorCarrier(ctx, user)
	if err != nil {
		return BidActionResult{}, err
	}
	helper := ""
	if in.HelperDriverCode != nil {
		helper = strings.TrimSpace(*in.HelperDriverCode)
	}
	err = s.repo.inTx(ctx, func(ctx context.Context) error {
		q, b, err := s.lockBidForVendor(ctx, code, carrier)
		if err != nil {
			return err
		}
		if deref(b.StatusCode) != BBApproved || deref(q.StatusCode) != BRVehicleInfoPending {
			return invalidTransition(fmt.Sprintf("Bid %s is %s, so vehicle details cannot be added.", b.Code, deref(b.StatusCode)), deref(b.StatusCode))
		}
		if err := s.fleet.CheckVehicle(ctx, carrier, in.VehicleCode, deref(q.VehicleTypeCode)); err != nil {
			return fleetError(err, "Choose an active vehicle of your fleet with the requested type.")
		}
		if err := s.fleet.CheckDriver(ctx, carrier, in.DriverCode); err != nil {
			return fleetError(err, "Choose an active driver of your fleet.")
		}
		if helper != "" {
			if helper == in.DriverCode {
				return refused(http.StatusUnprocessableEntity, "DRIVER_NOT_ELIGIBLE", "The helper driver must be a different person from the driver.")
			}
			if err := s.fleet.CheckDriver(ctx, carrier, helper); err != nil {
				return fleetError(err, "Choose an active helper driver of your fleet.")
			}
		}
		b.VehicleCode, b.DriverCode, b.StatusCode = &in.VehicleCode, &in.DriverCode, ptr(BBConfirmed)
		b.HelperDriverCode = nil
		if helper != "" {
			b.HelperDriverCode = &helper
		}
		if err := s.repo.saveBid(ctx, b, user.Username); err != nil {
			return err
		}
		if err := s.repo.setRequestStatus(ctx, q.Code, BRConfirmed, user.Username, nil); err != nil {
			return err
		}
		return s.repo.addHistory(ctx, q.Code, &b.Code, BRConfirmed,
			fmt.Sprintf("%s added vehicle and driver; booking confirmed", s.repo.carrierName(ctx, carrier)), "", user.Username)
	})
	if err != nil {
		return BidActionResult{}, err
	}
	return s.actionResult(ctx, code, BidActionResult{})
}

// ---- dispatcher: approve ----

func (s *Service) Approve(ctx context.Context, code, remarks string) (BidActionResult, error) {
	actor := basemodel.Actor(ctx)
	remarks = strings.TrimSpace(remarks)
	if len(remarks) > 500 {
		return BidActionResult{}, validation("remarks must be at most 500 characters", nil)
	}
	var result BidActionResult
	err := s.repo.inTx(ctx, func(ctx context.Context) error {
		peek, err := s.repo.getBid(ctx, code, false)
		if isNoRows(err) || !codes.Validate(codes.BID, code) {
			return errNotFound
		}
		if err != nil {
			return err
		}
		q, err := s.lockRequest(ctx, deref(peek.BookingRequestCode))
		if err != nil {
			return err
		}
		if deref(q.StatusCode) != BRPendingApproval {
			return invalidTransition(fmt.Sprintf("Request %s is %s, so no bid can be approved.", q.Code, deref(q.StatusCode)), deref(q.StatusCode))
		}
		text := "approved by dispatcher"
		if remarks != "" {
			text += ": " + remarks
		}
		rejected, err := s.approveLocked(ctx, q, code, actor, text)
		result.RejectedBidCodes = rejected
		return err
	})
	if err != nil {
		return BidActionResult{}, err
	}
	return s.actionResult(ctx, code, result)
}

// approveLocked runs inside a transaction that holds the request lock.
func (s *Service) approveLocked(ctx context.Context, q request, winnerCode, actor, text string) ([]string, error) {
	bids, err := s.repo.bidsOfRequest(ctx, q.Code, true)
	if err != nil {
		return nil, err
	}
	idx := slices.IndexFunc(bids, func(b bid) bool { return b.Code == winnerCode })
	if idx < 0 {
		return nil, errNotFound
	}
	if deref(bids[idx].StatusCode) != BBAccepted {
		return nil, invalidTransition(fmt.Sprintf("Bid %s is %s and cannot be approved.", winnerCode, deref(bids[idx].StatusCode)), deref(bids[idx].StatusCode))
	}
	now := s.now()
	var rejected []string
	for _, b := range bids {
		switch {
		case b.Code == winnerCode:
			b.StatusCode, b.IsApproved, b.ApprovedBy, b.ApprovedAt = ptr(BBApproved), ptr(true), &actor, &now
		case deref(b.StatusCode) == BBPending || deref(b.StatusCode) == BBAccepted:
			b.StatusCode = ptr(BBRejected)
			rejected = append(rejected, b.Code)
		default:
			continue
		}
		if err := s.repo.saveBid(ctx, b, actor); err != nil {
			return nil, err
		}
	}
	due := now.Add(time.Duration(s.cfg.VehicleInfoHours) * time.Hour)
	if err := s.repo.setRequestStatus(ctx, q.Code, BRVehicleInfoPending, actor, &due); err != nil {
		return nil, err
	}
	winner := s.repo.carrierName(ctx, deref(bids[idx].VendorCode))
	if err := s.repo.addHistory(ctx, q.Code, &winnerCode, BBApproved, fmt.Sprintf("%s %s", winner, text), "", actor); err != nil {
		return nil, err
	}
	for _, b := range bids {
		if slices.Contains(rejected, b.Code) {
			c := b.Code
			name := s.repo.carrierName(ctx, deref(b.VendorCode))
			if err := s.repo.addHistory(ctx, q.Code, &c, BBRejected, name+" rejected because another bid was approved", "", actor); err != nil {
				return nil, err
			}
		}
	}
	return rejected, nil
}

// ---- expiry job ----

// Expire closes bidding on requests whose deadline passed. Each request runs in its own transaction.
func (s *Service) Expire(ctx context.Context) ([]string, error) {
	actor := basemodel.SystemUsername
	ctx = basemodel.WithActor(ctx, actor)
	var processed []string
	for range 500 {
		found := false
		err := s.repo.inTx(ctx, func(ctx context.Context) error {
			q, ok, err := s.repo.nextDueRequest(ctx, processed)
			if err != nil || !ok {
				return err
			}
			found = true
			processed = append(processed, q.Code)
			bids, err := s.repo.bidsOfRequest(ctx, q.Code, true)
			if err != nil {
				return err
			}
			accepted := []bid{}
			for _, b := range bids {
				switch deref(b.StatusCode) {
				case BBPending:
					b.StatusCode = ptr(BBExpired)
					if err := s.repo.saveBid(ctx, b, actor); err != nil {
						return err
					}
				case BBAccepted:
					accepted = append(accepted, b)
				}
			}
			switch {
			case len(accepted) == 0:
				if err := s.repo.setRequestStatus(ctx, q.Code, BRExpired, actor, nil); err != nil {
					return err
				}
				return s.repo.addHistory(ctx, q.Code, nil, BRExpired, "Bidding closed with no accepted bid; request expired", "", actor)
			case deref(q.ApprovalMode) == ApprovalAutoLowestRate:
				sort.SliceStable(accepted, func(i, j int) bool { return intvOr(accepted[i].Rank, 1<<30) < intvOr(accepted[j].Rank, 1<<30) })
				_, err := s.approveLocked(ctx, q, accepted[0].Code, actor, "approved automatically with the lowest rate when bidding closed")
				return err
			default:
				return s.repo.addHistory(ctx, q.Code, nil, deref(q.StatusCode), "Bidding closed; waiting for the dispatcher to approve", "", actor)
			}
		})
		if err != nil {
			return processed, err
		}
		if !found {
			break
		}
	}
	return processed, nil
}

// ---- helpers ----

func (s *Service) lockRequest(ctx context.Context, code string) (request, error) {
	if !codes.Validate(codes.BKR, code) {
		return request{}, errNotFound
	}
	q, err := s.repo.getRequest(ctx, code, true)
	if isNoRows(err) {
		return request{}, errNotFound
	}
	return q, err
}

// lockBidForVendor locks the request first, then the bid, and checks the bid is the vendor's.
func (s *Service) lockBidForVendor(ctx context.Context, code, carrier string) (request, bid, error) {
	if !codes.Validate(codes.BID, code) {
		return request{}, bid{}, errNotFound
	}
	peek, err := s.repo.getBid(ctx, code, false)
	if isNoRows(err) {
		return request{}, bid{}, errNotFound
	}
	if err != nil {
		return request{}, bid{}, err
	}
	if deref(peek.VendorCode) != carrier {
		return request{}, bid{}, &Error{Status: http.StatusForbidden, Code: "FORBIDDEN", Message: "This bid belongs to another vendor."}
	}
	q, err := s.lockRequest(ctx, deref(peek.BookingRequestCode))
	if err != nil {
		return request{}, bid{}, err
	}
	b, err := s.repo.getBid(ctx, code, true)
	return q, b, err
}

func (s *Service) biddingOpen(q request) error {
	if !isOpenRequest(deref(q.StatusCode)) {
		return &Error{Status: http.StatusConflict, Code: "REQUEST_CLOSED", Message: "This request is no longer open for bidding.", Details: map[string]any{"current": deref(q.StatusCode)}}
	}
	if q.BidExpiresAt != nil && !q.BidExpiresAt.After(s.now()) {
		return refused(http.StatusConflict, "BID_EXPIRED", "The bidding deadline has passed.")
	}
	return nil
}

// rerank orders the request's accepted bids: lowest rate first (rate mode), earlier response wins a tie.
func (s *Service) rerank(ctx context.Context, q request, changedBid string) error {
	bids, err := s.repo.bidsOfRequest(ctx, q.Code, false)
	if err != nil {
		return err
	}
	rateMode := deref(q.BidMode) == ModeAcceptWithRate
	var accepted []bid
	ranks := map[string]*int{}
	for _, b := range bids {
		if deref(b.StatusCode) == BBAccepted {
			accepted = append(accepted, b)
		} else if deref(b.StatusCode) == BBPending {
			ranks[b.Code] = nil
		}
	}
	sort.SliceStable(accepted, func(i, j int) bool {
		a, b := accepted[i], accepted[j]
		if rateMode && !rateOf(a.Rate).Equal(rateOf(b.Rate)) {
			return rateOf(a.Rate).LessThan(rateOf(b.Rate))
		}
		return timev(a.RespondedAt).Before(timev(b.RespondedAt))
	})
	for i, b := range accepted {
		ranks[b.Code] = ptr(i + 1)
	}
	if err := s.repo.setRanks(ctx, ranks); err != nil {
		return err
	}
	if rateMode {
		return s.repo.setLatestResponseRank(ctx, changedBid, ranks[changedBid])
	}
	return nil
}

func (s *Service) actionResult(ctx context.Context, code string, base BidActionResult) (BidActionResult, error) {
	b, err := s.repo.bidView(ctx, code)
	if err != nil {
		return BidActionResult{}, err
	}
	q, err := s.repo.getRequest(ctx, deref(b.BookingRequestCode), false)
	if err != nil {
		return BidActionResult{}, err
	}
	base.Bid, base.Request = b, RequestStatusRef{Code: q.Code, StatusCode: deref(q.StatusCode)}
	return base, nil
}

func (s *Service) vendorCarrier(ctx context.Context, user middleware.AuthUser) (string, error) {
	if !rbac.Can(user.Role, rbac.BidsRespondOwn) {
		return "", errForbidden
	}
	carrier, err := s.fleet.VendorCarrierCode(ctx, user.Code)
	if err != nil {
		if strings.Contains(err.Error(), "not linked") {
			return "", &Error{Status: http.StatusForbidden, Code: "FORBIDDEN", Message: err.Error()}
		}
		return "", err
	}
	return carrier, nil
}

func staff(role string) bool { return rbac.Can(role, rbac.BookingsRead) }

// vendorSafe hides other vendors' answers from a vendor's view of a request.
func vendorSafe(v *BookingRequest) {
	v.BidCount, v.AcceptedCount, v.BestRate, v.CustomerCode, v.CustomerName, v.CreatedBy = nil, nil, nil, nil, nil, nil
}

func fleetError(err error, message string) error {
	switch {
	case errors.Is(err, fleet.ErrVehicleNotEligible):
		return refused(http.StatusUnprocessableEntity, "VEHICLE_NOT_ELIGIBLE", message)
	case errors.Is(err, fleet.ErrDriverNotEligible):
		return refused(http.StatusUnprocessableEntity, "DRIVER_NOT_ELIGIBLE", message)
	}
	return err
}

func maxResponses(q request) int {
	if q.MaxBidResponses == nil || *q.MaxBidResponses < 1 {
		return 1
	}
	return *q.MaxBidResponses
}

func isNoRows(err error) bool { return errors.Is(err, pgx.ErrNoRows) }

func ptr[T any](v T) *T              { return &v }
func ptrTime(t time.Time) *time.Time { return &t }
func intv(p *int) int                { return intvOr(p, 0) }
func intvOr(p *int, fallback int) int {
	if p == nil {
		return fallback
	}
	return *p
}
func rateOf(p *money.Rate) decimal.Decimal {
	if p == nil {
		return decimal.Zero
	}
	return p.Decimal
}
func timev(p *time.Time) time.Time {
	if p == nil {
		return time.Time{}
	}
	return *p
}
func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

// inr formats an amount the Indian way: ₹1,23,456 (paise only when present).
func inr(v money.Rate) string {
	cents := v.Decimal.Shift(2).Round(0).IntPart()
	whole, paise := cents/100, cents%100
	s := strconv.FormatInt(whole, 10)
	if len(s) > 3 {
		head, tail := s[:len(s)-3], s[len(s)-3:]
		var parts []string
		for len(head) > 2 {
			parts = append([]string{head[len(head)-2:]}, parts...)
			head = head[:len(head)-2]
		}
		if head != "" {
			parts = append([]string{head}, parts...)
		}
		s = strings.Join(parts, ",") + "," + tail
	}
	if paise > 0 {
		s += fmt.Sprintf(".%02d", paise)
	}
	return "₹" + s
}
