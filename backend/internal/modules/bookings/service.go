package bookings

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/shopspring/decimal"
	"logistics/internal/shared/money"
	"net/http"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"logistics/internal/middleware"
	"logistics/internal/modules/bidpriorities"
	"logistics/internal/modules/fleet"
	"logistics/internal/rbac"
	"logistics/internal/shared/basemodel"
	"logistics/internal/shared/codes"
)

// Default expiry, in minutes, when neither the request nor the configuration says otherwise.
const (
	defaultRequestExpiryMin = 60
	defaultBidExpiryMin     = 15
	maxExpiryMin            = 7 * 24 * 60
)

// FleetPort is what the booking flow needs from the fleet module.
type FleetPort interface {
	VendorCarrierCode(ctx context.Context, userCode string) (string, error)
	ActiveVehicleType(ctx context.Context, code string) (bool, error)
	CheckVehicle(ctx context.Context, carrierCode, vehicleCode, vehicleTypeCode string) error
	VehicleForBooking(ctx context.Context, carrierCode, registration, vehicleTypeCode string) (code string, created bool, err error)
	CheckDriver(ctx context.Context, carrierCode, userCode string) error
}

// AllocationPort picks which vendors get a bid next (see bidpriorities.Service.NextGroup).
type AllocationPort interface {
	NextGroup(ctx context.Context, q bidpriorities.Query) (bidpriorities.Group, bool, error)
	BroadcastSettings(ctx context.Context) (bidpriorities.BroadcastSettings, error)
}

// BranchPort locks a branch for reading inside the caller's transaction.
type BranchPort interface {
	LockAssignmentBranch(ctx context.Context, code string) (bool, error)
}

type Service struct {
	repo      *Repository
	fleet     FleetPort
	branches  BranchPort
	allocator AllocationPort
	cfg       Config
	now       func() time.Time
}

func NewService(repo *Repository, fleetPort FleetPort, branches BranchPort, allocator AllocationPort, cfg Config) *Service {
	if cfg.RequestExpiryMin == 0 {
		cfg.RequestExpiryMin = defaultRequestExpiryMin
	}
	if cfg.BidExpiryMin == 0 {
		cfg.BidExpiryMin = defaultBidExpiryMin
	}
	if cfg.VehicleInfoHours == 0 {
		cfg.VehicleInfoHours = 6
	}
	cfg.DefaultBidWindowHours = (cfg.RequestExpiryMin + 59) / 60
	cfg.ApprovalModes = approvalModes
	if cfg.BidMode == ModeAcceptOnly {
		cfg.MaxBidResponses = 1
	}
	return &Service{repo: repo, fleet: fleetPort, branches: branches, allocator: allocator, cfg: cfg, now: func() time.Time { return time.Now().UTC() }}
}

func (s *Service) Config(ctx context.Context) (Config, error) {
	settings, err := s.allocator.BroadcastSettings(ctx)
	if err != nil {
		return Config{}, err
	}
	cfg := s.cfg
	cfg.BroadcastMode = string(settings.Mode)
	cfg.BidExpiryMin = settings.OfferMinutes(cfg.BidExpiryMin)
	return cfg, nil
}

func (s *Service) Customers(ctx context.Context) ([]Customer, error) { return s.repo.customers(ctx) }

// ---- dispatcher: requests ----

func (s *Service) CreateRequest(ctx context.Context, in CreateRequestInput) (BookingRequest, error) {
	actor := basemodel.Actor(ctx)
	fields := map[string]any{}
	if !codes.Validate(codes.BRN, in.OriginBranchCode) {
		fields["originBranchCode"] = "choose an origin branch"
	}
	// Origin and destination may be the same branch (a trip within the city).
	if !codes.Validate(codes.BRN, in.DestinationBranchCode) {
		fields["destinationBranchCode"] = "choose a destination branch"
	}
	in.CustomerCode = strings.TrimSpace(in.CustomerCode)
	in.CustomerName = strings.Join(strings.Fields(in.CustomerName), " ")
	in.SpecialInstructions = strings.TrimSpace(in.SpecialInstructions)
	switch {
	case in.CustomerCode == "" && in.CustomerName == "":
		fields["customerName"] = "enter the customer"
	case in.CustomerCode != "" && !codes.Validate(codes.USR, in.CustomerCode):
		fields["customerCode"] = "choose a customer"
	case in.CustomerCode == "" && utf8.RuneCountInString(in.CustomerName) > 120:
		fields["customerName"] = "must be at most 120 characters"
	}
	if utf8.RuneCountInString(in.SpecialInstructions) > 1000 || strings.ContainsRune(in.SpecialInstructions, 0) {
		fields["specialInstructions"] = "must be at most 1000 characters"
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
	if in.ExpiryInMin == 0 && in.BidWindowHours > 0 {
		in.ExpiryInMin = in.BidWindowHours * 60 // legacy input
	}
	if in.ExpiryInMin == 0 {
		in.ExpiryInMin = s.cfg.RequestExpiryMin
	}
	if in.ExpiryInMin < 1 || in.ExpiryInMin > maxExpiryMin {
		fields["expiryInMin"] = fmt.Sprintf("must be between 1 and %d", maxExpiryMin)
	}
	if in.BidExpiryInMin < 0 || in.BidExpiryInMin > maxExpiryMin {
		fields["bidExpiryInMin"] = fmt.Sprintf("must be between 1 and %d", maxExpiryMin)
	}
	if in.BookingTypeCode != "" && !codes.Validate(codes.BTY, in.BookingTypeCode) {
		fields["bookingTypeCode"] = "choose a booking type"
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
		if err := s.checkCreateOrigin(ctx, in.OriginBranchCode, true); err != nil {
			return err
		}
		mode, maxResp := s.cfg.BidMode, s.cfg.MaxBidResponses
		supportBidding := true
		detailsRequired, dueHours := ptr(true), ptr(s.cfg.VehicleInfoHours)
		var typeCode, typeName *string
		if in.BookingTypeCode != "" {
			selected, err := s.bookingTypeForRequest(ctx, in.BookingTypeCode)
			if err != nil {
				return err
			}
			typeCode, typeName = &selected.Code, selected.Name
			supportBidding = selected.SupportBidding == nil || *selected.SupportBidding
			mode = ModeAcceptWithRate
			if selected.MaxBidResponses != nil {
				maxResp = *selected.MaxBidResponses
			}
			if !*selected.AllowVendorBidding {
				mode, maxResp = ModeAcceptOnly, 1
			}
		}
		for _, f := range []struct{ key, code string }{{"originBranchCode", in.OriginBranchCode}, {"destinationBranchCode", in.DestinationBranchCode}} {
			active, err := s.branches.LockAssignmentBranch(ctx, f.code)
			if isNoRows(err) || (err == nil && !active) {
				return validation("Some fields need attention.", map[string]any{f.key: "must be an active branch"})
			}
			if err != nil {
				return err
			}
		}
		if in.CustomerCode != "" {
			if ok, err := s.repo.activeCustomer(ctx, in.CustomerCode); err != nil || !ok {
				if err != nil {
					return err
				}
				return validation("Some fields need attention.", map[string]any{"customerCode": "must be an active customer account"})
			}
		}
		if ok, err := s.fleet.ActiveVehicleType(ctx, in.VehicleTypeCode); err != nil || !ok {
			if err != nil {
				return err
			}
			return validation("Some fields need attention.", map[string]any{"vehicleTypeCode": "must be an active vehicle type"})
		}
		rule, err := s.selectAllocationRule(ctx, in)
		if err != nil {
			return err
		}
		q := request{
			BookingTypeCode: typeCode, BookingTypeName: typeName, SupportBidding: &supportBidding, AllocationRuleCode: &rule.Code,
			VehicleDetailsRequired: detailsRequired, VehicleDetailsDueHours: dueHours,
			OriginBranchCode: &in.OriginBranchCode, DestinationBranchCode: &in.DestinationBranchCode, CustomerCode: nonEmpty(in.CustomerCode),
			CustomerName: nonEmpty(in.CustomerName), SpecialInstructions: nonEmpty(in.SpecialInstructions),
			VehicleTypeCode: &in.VehicleTypeCode, AppointmentTime: ptrTime(in.AppointmentTime.UTC()), DeliveryTime: ptrTime(in.DeliveryTime.UTC()),
			BaseRate: in.BaseRate, AdditionalData: in.AdditionalData,
		}
		if !supportBidding {
			q.StatusCode = ptr(BRPendingAllocation)
			code, err = s.repo.insertRequest(ctx, q, actor)
			if err != nil {
				return err
			}
			return s.repo.addHistory(ctx, code, nil, BRPendingAllocation, "Request created; ready for allocation", "", actor)
		}
		approvalMode := approvalForStrategy(deref(rule.Strategy))
		if typeCode != nil && mode == ModeAcceptOnly && approvalMode == ApprovalAutoLowestRate {
			return validation("Some fields need attention.", map[string]any{"approvalMode": "lowest-rate approval needs vendors to set their own rates"})
		}
		broadcast, err := s.allocator.BroadcastSettings(ctx)
		if err != nil {
			return err
		}
		if in.BidExpiryInMin == 0 {
			in.BidExpiryInMin = broadcast.OfferMinutes(s.cfg.BidExpiryMin)
		}
		group, ok, err := s.allocator.NextGroup(ctx, bidpriorities.Query{
			BroadcastMode: broadcast.Mode, OriginBranchCode: in.OriginBranchCode, DestinationBranchCode: in.DestinationBranchCode, VehicleTypeCode: in.VehicleTypeCode,
			PickupAt: in.AppointmentTime})
		if err != nil {
			return err
		}
		if !ok {
			if len(group.Skipped) > 0 {
				return refused(http.StatusUnprocessableEntity, "NO_ELIGIBLE_VENDOR",
					fmt.Sprintf("No carrier on this lane has a free vehicle that day (%s). Choose another day, or switch off the \"Free vehicle on the pickup day\" allocation criteria.", group.Skipped[0].Reason))
			}
			return refused(http.StatusUnprocessableEntity, "NO_ELIGIBLE_VENDOR", "No carrier is set up for this lane and vehicle type with an active vehicle, so nobody could bid.")
		}
		expires := now.Add(time.Duration(in.ExpiryInMin) * time.Minute)
		q.BidExpiryInMin, q.BidBroadcastMode = &in.BidExpiryInMin, ptr(string(broadcast.Mode))
		q.BidMode, q.MaxBidResponses, q.ApprovalMode = &mode, &maxResp, &approvalMode
		q.ExpiryInMin, q.ExpiryDatetime, q.CurrentPriority = &in.ExpiryInMin, &expires, &group.Priority
		q.StatusCode = ptr(BRPendingBID)
		code, err = s.repo.insertRequest(ctx, q, actor)
		if err != nil {
			return err
		}
		prefix := fmt.Sprintf("%s%d: ", requestCreatedPrefix, group.Priority)
		if broadcast.Mode == bidpriorities.BroadcastAllAtOnce {
			prefix = requestBroadcastPrefix
		}
		if err := s.repo.addHistory(ctx, code, nil, BRPendingBID, prefix+fmt.Sprintf("bids sent to %d vendor%s", len(group.CarrierCodes), plural(len(group.CarrierCodes))), "", actor); err != nil {
			return err
		}
		return s.sendBids(ctx, code, group, in.BidExpiryInMin, expires, actor)
	})
	if err != nil {
		return BookingRequest{}, err
	}
	return s.GetRequest(ctx, code)
}

func (s *Service) GetRequest(ctx context.Context, code string) (BookingRequest, error) {
	v, err := s.visibleRequest(ctx, code)
	if err != nil {
		return BookingRequest{}, err
	}
	if v.Bids, err = s.repo.bidViews(ctx, code, "", "", dispatcherCode(ctx)); err != nil {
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
	for _, c := range []struct {
		value, field string
		prefix       string
	}{{f.OriginBranchCode, "originBranchCode", codes.BRN}, {f.DestinationBranchCode, "destinationBranchCode", codes.BRN},
		{f.VehicleTypeCode, "vehicleTypeCode", codes.VTY}} {
		if c.value != "" && !codes.Validate(c.prefix, c.value) {
			return nil, Page{}, validation(c.field+" is not a valid code", nil)
		}
	}
	if f.BookingTypeCode != "" && f.BookingTypeCode != "NONE" && !codes.Validate(codes.BTY, f.BookingTypeCode) {
		return nil, Page{}, validation("bookingTypeCode must be a booking type code or NONE", nil)
	}
	for _, d := range []struct{ value, field string }{{f.PickupFrom, "pickupFrom"}, {f.PickupTo, "pickupTo"}} {
		if d.value != "" {
			if _, err := time.Parse("2006-01-02", d.value); err != nil {
				return nil, Page{}, validation(d.field+" must be a date like 2026-12-15", nil)
			}
		}
	}
	if f.PickupFrom != "" && f.PickupTo != "" && f.PickupTo < f.PickupFrom {
		return nil, Page{}, validation("pickupTo must not be before pickupFrom", nil)
	}
	if len(f.Customer) > 120 {
		f.Customer = f.Customer[:120]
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
	list, total, err := s.repo.listRequests(ctx, f, dispatcherCode(ctx))
	return list, Page{Page: f.Page, PageSize: f.PageSize, Total: total}, err
}

func (s *Service) Summary(ctx context.Context) (map[string]int, error) {
	return s.repo.summary(ctx, dispatcherCode(ctx))
}

func (s *Service) History(ctx context.Context, code string) ([]HistoryItem, error) {
	if _, err := s.visibleRequest(ctx, code); err != nil {
		return nil, err
	}
	return s.repo.history(ctx, code)
}

func (s *Service) Rebroadcast(ctx context.Context, code string) (RebroadcastResult, error) {
	var result RebroadcastResult
	err := s.repo.inTx(ctx, func(ctx context.Context) error {
		request, err := s.lockRequest(ctx, code)
		if err != nil {
			return err
		}
		if err := s.biddingOpen(request); err != nil {
			return err
		}

		// The request lock serializes rebroadcast, expiry, and bid actions for this booking.
		bids, err := s.repo.bidsOfRequest(ctx, code, false)
		if err != nil {
			return err
		}
		priority := intvOr(request.CurrentPriority, 1)
		asked := make([]string, 0, len(bids))
		bidMinutes := intvOr(request.BidExpiryInMin, s.cfg.BidExpiryMin)
		for _, bid := range bids {
			asked = append(asked, deref(bid.VendorCode))
			if request.BidExpiryInMin == nil && intvOr(bid.Priority, 1) == priority && bid.ExpiryInMin != nil {
				bidMinutes = *bid.ExpiryInMin
			}
		}
		group, ok, err := s.allocator.NextGroup(ctx, bidpriorities.Query{
			BroadcastMode:         bidpriorities.BroadcastMode(deref(request.BidBroadcastMode)),
			OriginBranchCode:      deref(request.OriginBranchCode),
			DestinationBranchCode: deref(request.DestinationBranchCode),
			VehicleTypeCode:       deref(request.VehicleTypeCode),
			AfterPriority:         priority - 1,
			ExcludeCarriers:       asked,
			PickupAt:              timev(request.AppointmentTime),
		})
		if err != nil {
			return err
		}
		if !ok || group.Priority != priority {
			return nil
		}
		if group.OneAtATime {
			// Carriers are asked one at a time: the next one waits until the current one has answered.
			for _, bid := range bids {
				if intvOr(bid.Priority, 1) == priority && deref(bid.StatusCode) == BBPending {
					return nil
				}
			}
		}

		if err := s.biddingOpen(request); err != nil {
			return err
		}
		deadline := s.now().Add(time.Duration(bidMinutes) * time.Minute)
		if request.ExpiryDatetime != nil {
			deadline = *request.ExpiryDatetime
		}
		actor := basemodel.Actor(ctx)
		count := len(group.CarrierCodes)
		if err := s.repo.addHistory(ctx, code, nil, deref(request.StatusCode),
			fmt.Sprintf("Request rebroadcast at priority %d; bids sent to %d new carrier%s", priority, count, plural(count)), "", actor); err != nil {
			return err
		}
		if err := s.sendBids(ctx, code, group, bidMinutes, deadline, actor); err != nil {
			return err
		}
		result.AddedBidCount = count
		return nil
	})
	if err != nil {
		return RebroadcastResult{}, err
	}
	return result, nil
}

// approvalWords names an approval mode for the history.
var approvalWords = map[string]string{ApprovalManual: "manual approval", ApprovalAutoFirstAccept: "auto approve first accept", ApprovalAutoLowestRate: "auto approve lowest rate"}

// UpdateRequest changes the pickup and delivery times, base rate or approval mode while the request is still
// waiting for its first acceptance (status Pending, bidding open). Lane, vehicle type and customer decide who
// was asked, so they cannot change: cancel and create a new request for that. Carriers already asked see the new
// terms on their open bid.
func (s *Service) UpdateRequest(ctx context.Context, code string, in UpdateRequestInput) (BookingRequest, error) {
	actor := basemodel.Actor(ctx)
	if in.Version == nil {
		return BookingRequest{}, validation("Some fields need attention.", map[string]any{"version": "send the version you are editing"})
	}
	if in.AppointmentTime == nil && in.DeliveryTime == nil && in.BaseRate == nil && in.ApprovalMode == nil {
		return BookingRequest{}, validation("Change at least one of appointmentTime, deliveryTime, baseRate or approvalMode.", nil)
	}
	err := s.repo.inTx(ctx, func(ctx context.Context) error {
		q, err := s.lockRequest(ctx, code)
		if err != nil {
			return err
		}
		if deref(q.StatusCode) != BRPendingBID {
			return invalidTransition(fmt.Sprintf("Request %s can be edited only while no carrier has accepted it.", q.Code), deref(q.StatusCode))
		}
		if err := s.biddingOpen(q); err != nil {
			return err
		}
		if q.Version != nil && *in.Version != *q.Version {
			return refused(http.StatusConflict, "STALE_VERSION", "This request changed since you opened it. Reload and try again.")
		}
		old := q
		if in.AppointmentTime != nil {
			q.AppointmentTime = ptrTime(in.AppointmentTime.UTC())
		}
		if in.DeliveryTime != nil {
			q.DeliveryTime = ptrTime(in.DeliveryTime.UTC())
		}
		if in.BaseRate != nil {
			q.BaseRate = in.BaseRate
		}
		if in.ApprovalMode != nil {
			if q.BookingTypeCode != nil && deref(q.BidMode) == ModeAcceptOnly && *in.ApprovalMode == ApprovalAutoLowestRate {
				return validation("Some fields need attention.", map[string]any{"approvalMode": "lowest-rate approval needs vendors to set their own rates"})
			}
			q.ApprovalMode = in.ApprovalMode
		}
		fields := map[string]any{}
		if in.AppointmentTime != nil && !timev(q.AppointmentTime).After(s.now()) {
			fields["appointmentTime"] = "must be in the future"
		}
		if !timev(q.DeliveryTime).After(timev(q.AppointmentTime)) {
			fields["deliveryTime"] = "must be after the appointment time"
		}
		if q.BaseRate == nil || !q.BaseRate.Positive() {
			fields["baseRate"] = "must be above zero"
		}
		if !slices.Contains(approvalModes, deref(q.ApprovalMode)) {
			fields["approvalMode"] = "must be MANUAL, AUTO_FIRST_ACCEPT or AUTO_LOWEST_RATE"
		}
		if len(fields) > 0 {
			return validation("Some fields need attention.", fields)
		}
		if deref(old.ApprovalMode) != deref(q.ApprovalMode) {
			if err := s.updateLegacyAllocationRule(ctx, &q, old); err != nil {
				return err
			}
		}
		var changes []string
		if !timev(old.AppointmentTime).Equal(timev(q.AppointmentTime)) {
			changes = append(changes, "pickup time")
		}
		if !timev(old.DeliveryTime).Equal(timev(q.DeliveryTime)) {
			changes = append(changes, "delivery time")
		}
		if !rateOf(old.BaseRate).Equal(rateOf(q.BaseRate)) {
			changes = append(changes, fmt.Sprintf("base rate %s → %s", inr(*old.BaseRate), inr(*q.BaseRate)))
		}
		if deref(old.ApprovalMode) != deref(q.ApprovalMode) {
			changes = append(changes, fmt.Sprintf("approval %s → %s", approvalWords[deref(old.ApprovalMode)], approvalWords[deref(q.ApprovalMode)]))
		}
		if len(changes) == 0 {
			return validation("Nothing changed: the request already has these terms.", nil)
		}
		if err := s.repo.updateTerms(ctx, q, actor); err != nil {
			return err
		}
		return s.repo.addHistory(ctx, q.Code, nil, BRPendingBID, "Request edited: "+strings.Join(changes, ", "), "", actor)
	})
	if err != nil {
		return BookingRequest{}, err
	}
	return s.GetRequest(ctx, code)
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
		if err := s.repo.supersedeAllocation(ctx, q.Code, actor); err != nil {
			return err
		}
		// A request cancelled while the approved carrier's vehicle details are overdue records that as the reason.
		reasonCode := ReasonRequestCancelled
		if deref(q.StatusCode) == BRVehicleInfoPending && q.VehicleInfoDueAt != nil && !q.VehicleInfoDueAt.After(s.now()) {
			reasonCode = ReasonVehicleDetailsMiss
		}
		reason, reasonName := s.reason(ctx, reasonCode)
		if err := s.repo.setExpiryReason(ctx, "booking_requests", q.Code, reason); err != nil {
			return err
		}
		for _, b := range bids {
			if canMoveBid(deref(b.StatusCode), BBCancelled) {
				b.StatusCode = ptr(BBCancelled)
				if err := s.repo.saveBid(ctx, b, actor); err != nil {
					return err
				}
				if err := s.repo.setExpiryReason(ctx, "booking_bids", b.Code, reason); err != nil {
					return err
				}
				if err := s.addBidHistory(ctx, q.Code, b.Code, deref(b.VendorCode), BBCancelled, withReason("Bid to %s cancelled with the request", strings.ReplaceAll(reasonName, "%", "%%")), actor); err != nil {
					return err
				}
			}
		}
		text := "Cancelled by dispatcher"
		if remarks != "" {
			text += ": " + remarks
		}
		return s.repo.addHistory(ctx, q.Code, nil, BRCancelled, withReason(text, reasonName), remarks, actor)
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
		return s.repo.bidViews(ctx, requestCode, "", status, dispatcherCode(ctx))
	}
	carrier, err := s.vendorCarrier(ctx, user)
	if err != nil {
		return nil, err
	}
	list, err := s.repo.bidViews(ctx, requestCode, carrier, status, nil)
	if err != nil {
		return nil, err
	}
	cache := map[string]*BookingRequest{}
	for i := range list {
		rc := deref(list[i].BookingRequestCode)
		if _, ok := cache[rc]; !ok {
			v, err := s.repo.requestView(ctx, rc, nil)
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
	v, err := s.visibleRequest(ctx, deref(b.BookingRequestCode))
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
	b, err := s.repo.bidView(ctx, code, dispatcherCode(ctx))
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
		return s.Decline(ctx, code, in)
	default:
		return BidActionResult{}, validation("status must be ACCEPTED or REJECTED", map[string]any{"status": "must be ACCEPTED or REJECTED"})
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
		if b.ExpiryDatetime != nil && !b.ExpiryDatetime.After(s.now()) {
			return refused(http.StatusConflict, "BID_EXPIRED", "The time to respond to this bid has passed.")
		}
		if in.Version != nil && b.Version != nil && *in.Version != *b.Version {
			return refused(http.StatusConflict, "STALE_VERSION", "This bid changed since you opened it. Reload and try again.")
		}
		rule, err := s.allocationRuleForRequest(ctx, q)
		if err != nil {
			return err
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
			if err := checkRateCeiling(q, rule, in.Rate); err != nil {
				return err
			}
			if err := s.repo.insertResponse(ctx, b.Code, intv(b.ResponseCount)+1, *in.Rate, user.Username); err != nil {
				return err
			}
			b.Rate, b.ResponseCount = in.Rate, ptr(intv(b.ResponseCount)+1)
			text += " at " + inr(*in.Rate)
		} else if in.Rate != nil {
			return refused(http.StatusUnprocessableEntity, "RATE_NOT_ALLOWED", "This request is accept-only. Accept without a rate.")
		} else if err := checkRateCeiling(q, rule, q.BaseRate); err != nil {
			return err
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
		result, err = s.tryFirstAcceptAward(ctx, q, rule)
		return err
	})
	if err != nil {
		return BidActionResult{}, err
	}
	return s.actionResult(ctx, code, result)
}

// Decline lets a vendor turn down a pending bid. The bid becomes BB_REJECTED. When that leaves nobody at the
// request's current priority who can still accept, the next priority group gets bids straight away (the same
// step the expiry job takes when bids time out); with no group left the request expires.
func (s *Service) Decline(ctx context.Context, code string, in StatusInput) (BidActionResult, error) {
	if in.Rate != nil {
		return BidActionResult{}, refused(http.StatusUnprocessableEntity, "RATE_NOT_ALLOWED", "Declining takes no rate.")
	}
	remarks := strings.TrimSpace(in.Remarks)
	if len([]rune(remarks)) > 500 {
		return BidActionResult{}, validation("The reason is too long.", map[string]any{"remarks": "must be at most 500 characters"})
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
		if deref(b.StatusCode) != BBPending {
			return invalidTransition(fmt.Sprintf("Bid %s is %s and cannot be declined.", b.Code, deref(b.StatusCode)), deref(b.StatusCode))
		}
		if b.ExpiryDatetime != nil && !b.ExpiryDatetime.After(s.now()) {
			return refused(http.StatusConflict, "BID_EXPIRED", "The time to respond to this bid has passed.")
		}
		if in.Version != nil && b.Version != nil && *in.Version != *b.Version {
			return refused(http.StatusConflict, "STALE_VERSION", "This bid changed since you opened it. Reload and try again.")
		}
		now := s.now()
		b.StatusCode, b.RespondedAt = ptr(BBRejected), &now
		if err := s.repo.saveBid(ctx, b, user.Username); err != nil {
			return err
		}
		if err := s.repo.addHistory(ctx, q.Code, &b.Code, BBRejected, s.repo.carrierName(ctx, carrier)+" declined", remarks, user.Username); err != nil {
			return err
		}
		// Only a request still waiting for its first accept moves on; one with an accepted bid waits for approval.
		if deref(q.StatusCode) != BRPendingBID {
			return nil
		}
		return s.escalate(ctx, q)
	})
	if err != nil {
		return BidActionResult{}, err
	}
	return s.actionResult(ctx, code, BidActionResult{})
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
		rule, err := s.allocationRuleForRequest(ctx, q)
		if err != nil {
			return err
		}
		if err := checkRateCeiling(q, rule, in.Rate); err != nil {
			return err
		}
		if err := s.repo.insertResponse(ctx, b.Code, intv(b.ResponseCount)+1, *in.Rate, user.Username); err != nil {
			return err
		}
		b.Rate, b.ResponseCount = in.Rate, ptr(intv(b.ResponseCount)+1)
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
	in, err = cleanVehicleDetails(in)
	if err != nil {
		return BidActionResult{}, err
	}
	err = s.repo.inTx(ctx, func(ctx context.Context) error {
		q, b, err := s.lockBidForVendor(ctx, code, carrier)
		if err != nil {
			return err
		}
		if deref(b.StatusCode) != BBApproved || deref(q.StatusCode) != BRVehicleInfoPending {
			return invalidTransition(fmt.Sprintf("Bid %s is %s, so vehicle details cannot be added.", b.Code, deref(b.StatusCode)), deref(b.StatusCode))
		}
		if q.VehicleInfoDueAt != nil && !q.VehicleInfoDueAt.After(s.now()) {
			rule, err := s.allocationRuleForRequest(ctx, q)
			if err != nil {
				return err
			}
			if isTrue(rule.FallbackToNextRanked) {
				return refused(http.StatusConflict, "VEHICLE_DETAILS_DEADLINE_PASSED", "The vehicle details deadline has passed.")
			}
		}
		typedVehicle := in.VehicleNumber != ""
		addedToFleet := false
		if typedVehicle {
			// A typed-in vehicle becomes (or matches) a vehicle of the vendor's fleet.
			code, created, err := s.fleet.VehicleForBooking(ctx, carrier, in.VehicleNumber, deref(q.VehicleTypeCode))
			if err != nil {
				return fleetError(err, fmt.Sprintf("%s is already registered to another carrier, as another vehicle type, or switched off. Choose another vehicle.", in.VehicleNumber))
			}
			in.VehicleCode, addedToFleet = code, created
		} else if err := s.fleet.CheckVehicle(ctx, carrier, in.VehicleCode, deref(q.VehicleTypeCode)); err != nil {
			return fleetError(err, "Choose an active vehicle of your fleet with the requested type.")
		}
		if in.DriverCode != "" {
			if err := s.fleet.CheckDriver(ctx, carrier, in.DriverCode); err != nil {
				return fleetError(err, "Choose an active driver of your fleet.")
			}
		}
		if helper != "" {
			if helper == in.DriverCode {
				return refused(http.StatusUnprocessableEntity, "DRIVER_NOT_ELIGIBLE", "The helper driver must be a different person from the driver.")
			}
			if err := s.fleet.CheckDriver(ctx, carrier, helper); err != nil {
				return fleetError(err, "Choose an active helper driver of your fleet.")
			}
		}
		b.VehicleCode, b.DriverCode, b.StatusCode = nonEmpty(in.VehicleCode), nonEmpty(in.DriverCode), ptr(BBConfirmed)
		b.HelperDriverCode = nil
		if helper != "" {
			b.HelperDriverCode = &helper
		}
		if err := s.repo.saveBid(ctx, b, user.Username); err != nil {
			return err
		}
		if err := s.repo.saveVehicleDetails(ctx, b, in, typedVehicle, helper, user.Username); err != nil {
			return err
		}
		if addedToFleet {
			if err := s.repo.addHistory(ctx, q.Code, &b.Code, BRConfirmed,
				fmt.Sprintf("%s added vehicle %s to its fleet", s.repo.carrierName(ctx, carrier), in.VehicleNumber), "", user.Username); err != nil {
				return err
			}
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

var (
	vehicleNumberPattern = regexp.MustCompile(`^[A-Z0-9][A-Z0-9 -]{2,18}[A-Z0-9]$`)
	phonePattern         = regexp.MustCompile(`^\+?[0-9][0-9 -]{5,18}[0-9]$`)
)

func nonEmpty(v string) *string {
	if v == "" {
		return nil
	}
	return &v
}

// cleanVehicleDetails trims the input and checks that it names exactly one vehicle and one driver.
func cleanVehicleDetails(in VehicleDetailsInput) (VehicleDetailsInput, error) {
	in.VehicleCode, in.DriverCode = strings.TrimSpace(in.VehicleCode), strings.TrimSpace(in.DriverCode)
	in.VehicleNumber = strings.Join(strings.Fields(strings.ToUpper(in.VehicleNumber)), " ")
	in.DriverName = strings.Join(strings.Fields(in.DriverName), " ")
	in.DriverPhone = strings.TrimSpace(in.DriverPhone)
	fields := map[string]any{}
	switch {
	case in.VehicleCode != "" && in.VehicleNumber != "":
		fields["vehicleNumber"] = "choose a fleet vehicle or type a registration number, not both"
	case in.VehicleCode == "" && in.VehicleNumber == "":
		fields["vehicleCode"] = "choose a vehicle or type its registration number"
	case in.VehicleNumber != "" && !vehicleNumberPattern.MatchString(in.VehicleNumber):
		fields["vehicleNumber"] = "enter a registration number such as DL 1L AB 4821"
	}
	manualDriver := in.DriverName != "" || in.DriverPhone != ""
	switch {
	case in.DriverCode != "" && manualDriver:
		fields["driverName"] = "choose a fleet driver or type the driver's details, not both"
	case in.DriverCode == "" && !manualDriver:
		fields["driverCode"] = "choose a driver or type the driver's name and phone"
	case manualDriver:
		if in.DriverName == "" || utf8.RuneCountInString(in.DriverName) > 100 {
			fields["driverName"] = "enter the driver's name"
		}
		if !phonePattern.MatchString(in.DriverPhone) {
			fields["driverPhone"] = "enter a phone number such as 98765 43210"
		}
	}
	if len(fields) > 0 {
		return in, validation("Some fields need attention.", fields)
	}
	return in, nil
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
		rule, err := s.allocationRuleForRequest(ctx, q)
		if err != nil {
			return err
		}
		rejected, err := s.approveLocked(ctx, q, code, award{
			rule: rule, kind: allocationManual, actor: actor, text: "approved by dispatcher", remarks: remarks,
		})
		result.RejectedBidCodes = rejected
		return err
	})
	if err != nil {
		return BidActionResult{}, err
	}
	return s.actionResult(ctx, code, result)
}

// approveLocked runs inside a transaction that holds the request lock.
func (s *Service) approveLocked(ctx context.Context, q request, winnerCode string, decision award) ([]string, error) {
	actor := decision.actor
	bids, err := s.repo.bidsOfRequest(ctx, q.Code, true)
	if err != nil {
		return nil, err
	}
	idx := slices.IndexFunc(bids, func(b bid) bool { return b.Code == winnerCode })
	if idx < 0 {
		return nil, errNotFound
	}
	winnerBid := bids[idx]
	status := deref(winnerBid.StatusCode)
	if status != BBAccepted && !(decision.kind == allocationFallback && status == BBRejected && winnerBid.Rank != nil) {
		return nil, invalidTransition(fmt.Sprintf("Bid %s is %s and cannot be approved.", winnerCode, status), status)
	}
	if err := checkRateCeiling(q, decision.rule, bidAwardRate(q, winnerBid)); err != nil {
		return nil, err
	}
	if decision.kind == allocationManual && isTrue(decision.rule.RequireRemarksOnOverride) && intv(winnerBid.Rank) != 1 && decision.remarks == "" {
		return nil, validation("Enter remarks to approve an offer outside rank 1.", map[string]any{"remarks": "required for a rank override"})
	}
	now := s.now()
	if err := s.writeAward(ctx, q, winnerBid, decision, now); err != nil {
		return nil, err
	}
	var rejected []string
	var approved bid
	for _, b := range bids {
		switch {
		case b.Code == winnerCode:
			b.StatusCode, b.IsApproved, b.ApprovedBy, b.ApprovedAt = ptr(BBApproved), ptr(true), &actor, &now
			approved = b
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
	detailsRequired := q.VehicleDetailsRequired == nil || *q.VehicleDetailsRequired
	var due *time.Time
	if detailsRequired {
		due = ptrTime(now.Add(time.Duration(intvOr(q.VehicleDetailsDueHours, s.cfg.VehicleInfoHours)) * time.Hour))
	}
	if err := s.repo.setRequestStatus(ctx, q.Code, BRVehicleInfoPending, actor, due); err != nil {
		return nil, err
	}
	winner := s.repo.carrierName(ctx, deref(bids[idx].VendorCode))
	if err := s.repo.addHistory(ctx, q.Code, &winnerCode, BBApproved, fmt.Sprintf("%s %s", winner, decision.text), decision.remarks, actor); err != nil {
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
	if !detailsRequired {
		approved.StatusCode = ptr(BBConfirmed)
		if err := s.repo.saveBid(ctx, approved, actor); err != nil {
			return nil, err
		}
		if err := s.repo.setRequestStatus(ctx, q.Code, BRConfirmed, actor, nil); err != nil {
			return nil, err
		}
		if err := s.repo.addHistory(ctx, q.Code, &winnerCode, BBConfirmed,
			"Booking confirmed at approval; vehicle details are optional for this booking type", "", actor); err != nil {
			return nil, err
		}
	}
	return rejected, nil
}

// ---- allocation and expiry ----

// sendBids creates one pending bid per carrier of the priority group. Each bid stays open for bidMin minutes,
// but never past the request's own deadline.
func (s *Service) sendBids(ctx context.Context, requestCode string, group bidpriorities.Group, bidMin int, requestExpires time.Time, actor string) error {
	expires := s.now().Add(time.Duration(bidMin) * time.Minute)
	if expires.After(requestExpires) {
		expires = requestExpires
	}
	for _, skip := range group.Skipped {
		if err := s.repo.addHistory(ctx, requestCode, nil, BRPendingBID,
			fmt.Sprintf("%s skipped: %s", s.repo.carrierName(ctx, skip.CarrierCode), skip.Reason), "", actor); err != nil {
			return err
		}
	}
	for _, v := range group.CarrierCodes {
		code, err := s.repo.insertBid(ctx, requestCode, v, group.Priority, bidMin, expires, actor)
		if err != nil {
			return err
		}
		why := ""
		if r := group.Reasons[v]; r != "" {
			why = " · " + strings.ReplaceAll(r, "%", "%%")
		}
		if err := s.addBidHistory(ctx, requestCode, code, v, BBPending, fmt.Sprintf(bidSentPrefix+"%%s (priority %d%s)", group.Priority, why), actor); err != nil {
			return err
		}
	}
	return nil
}

// addBidHistory logs one step of a bid; text holds a %s for the carrier's name.
func (s *Service) addBidHistory(ctx context.Context, requestCode, bidCode, carrierCode, status, text, actor string) error {
	return s.repo.addHistory(ctx, requestCode, &bidCode, status, fmt.Sprintf(text, s.repo.carrierName(ctx, carrierCode)), "", actor)
}

// Expire is the auto-expiry job (the API runs it on a timer, BID_EXPIRY_EVERY). In two passes:
//  1. Bids past their own expiry become BB_EXPIRED. When that leaves a request still waiting for its first accept
//     with nobody left to answer at its current priority, the next priority group gets bids; with no group left
//     the request expires.
//  2. Requests past their deadline close: pending bids expire, then the request expires, or is auto-approved
//     (lowest rate) when it asked for that.
//
// Each request runs in its own transaction. It returns the codes of the requests it changed.
func (s *Service) Expire(ctx context.Context) ([]string, error) {
	ctx = basemodel.WithActor(ctx, basemodel.SystemUsername)
	var processed []string
	for range 500 {
		code, err := s.expireOne(ctx, s.repo.nextRequestWithDueBid, s.expireDueBids, processed)
		if err != nil || code == "" {
			if err != nil {
				return processed, err
			}
			break
		}
		processed = append(processed, code)
	}
	var done []string // pass 2 starts fresh: a request handled in pass 1 may also be past its deadline
	for range 500 {
		code, err := s.expireOne(ctx, s.repo.nextDueRequest, s.closeRequest, done)
		if err != nil || code == "" {
			if err != nil {
				return processed, err
			}
			break
		}
		done = append(done, code)
		if !slices.Contains(processed, code) {
			processed = append(processed, code)
		}
	}
	done = nil
	for range 500 {
		code, err := s.expireOne(ctx, s.repo.nextDueAllocation, s.fallbackAllocation, done)
		if err != nil {
			return processed, err
		}
		if code == "" {
			break
		}
		done = append(done, code)
		if !slices.Contains(processed, code) {
			processed = append(processed, code)
		}
	}
	return processed, nil
}

// expireOne claims the next request with claim, handles it with handle in one transaction, and returns its code.
func (s *Service) expireOne(ctx context.Context, claim func(context.Context, []string, *string) (request, bool, error),
	handle func(context.Context, request) error, skip []string) (string, error) {
	var code string
	err := s.repo.inTx(ctx, func(ctx context.Context) error {
		q, ok, err := claim(ctx, skip, dispatcherCode(ctx))
		if err != nil || !ok {
			return err
		}
		if err := s.checkDispatcherOrigin(ctx, deref(q.OriginBranchCode), true); err != nil {
			if err == errNotFound {
				return nil
			}
			return err
		}
		code = q.Code
		return handle(ctx, q)
	})
	return code, err
}

// expireDueBids closes the pending bids whose own expiry passed and moves the request on if nobody is left.
func (s *Service) expireDueBids(ctx context.Context, q request) error {
	actor := basemodel.SystemUsername
	bids, err := s.repo.bidsOfRequest(ctx, q.Code, true)
	if err != nil {
		return err
	}
	expired := 0
	reason, reasonName := s.reason(ctx, ReasonDeadlinePassed)
	for _, b := range bids {
		if deref(b.StatusCode) == BBPending && b.ExpiryDatetime != nil && !b.ExpiryDatetime.After(s.now()) {
			b.StatusCode = ptr(BBExpired)
			if err := s.repo.saveBid(ctx, b, actor); err != nil {
				return err
			}
			if err := s.repo.setExpiryReason(ctx, "booking_bids", b.Code, reason); err != nil {
				return err
			}
			if err := s.addBidHistory(ctx, q.Code, b.Code, deref(b.VendorCode), BBExpired, withReason("Bid to %s expired without a response", strings.ReplaceAll(reasonName, "%", "%%")), actor); err != nil {
				return err
			}
			expired++
		}
	}
	if expired == 0 {
		return nil
	}
	if err := s.repo.addHistory(ctx, q.Code, nil, deref(q.StatusCode), fmt.Sprintf("%d bid%s at priority %d expired", expired, plural(expired), intvOr(q.CurrentPriority, 1)), "", actor); err != nil {
		return err
	}
	// Only a request still waiting for its first accept moves to the next priority, and only before its own deadline.
	if deref(q.StatusCode) != BRPendingBID || (q.ExpiryDatetime != nil && !q.ExpiryDatetime.After(s.now())) {
		return nil
	}
	return s.escalate(ctx, q)
}

// escalate sends the request to the next priority group once every bid of the current one has expired or been
// rejected. A group may hold several carriers; all of them get a bid at the same time. With no group left the
// request expires.
func (s *Service) escalate(ctx context.Context, q request) error {
	actor := basemodel.SystemUsername
	bids, err := s.repo.bidsOfRequest(ctx, q.Code, true)
	if err != nil {
		return err
	}
	current := intvOr(q.CurrentPriority, 1)
	asked := make([]string, 0, len(bids))
	bidMin := intvOr(q.BidExpiryInMin, s.cfg.BidExpiryMin)
	for _, b := range bids {
		asked = append(asked, deref(b.VendorCode))
		if intvOr(b.Priority, 1) != current {
			continue
		}
		if st := deref(b.StatusCode); st == BBPending || st == BBAccepted || st == BBApproved || st == BBConfirmed {
			return nil // someone at this priority can still answer
		}
		if q.BidExpiryInMin == nil && b.ExpiryInMin != nil {
			bidMin = *b.ExpiryInMin
		}
	}
	// Carriers of the current priority not asked yet come first (one-at-a-time criteria), then the next priority.
	mode := bidpriorities.BroadcastMode(deref(q.BidBroadcastMode))
	afterPriority := current - 1
	if mode == bidpriorities.BroadcastAllAtOnce {
		afterPriority = current
	}
	group, ok, err := s.allocator.NextGroup(ctx, bidpriorities.Query{
		BroadcastMode: mode, OriginBranchCode: deref(q.OriginBranchCode), DestinationBranchCode: deref(q.DestinationBranchCode),
		VehicleTypeCode: deref(q.VehicleTypeCode), AfterPriority: afterPriority, ExcludeCarriers: asked,
		PickupAt: timev(q.AppointmentTime)})
	if err != nil {
		return err
	}
	if !ok {
		if err := s.repo.setRequestStatus(ctx, q.Code, BRExpired, actor, nil); err != nil {
			return err
		}
		// Carriers left over but passed over for a full fleet make it a capacity problem, not a refusal.
		reasonCode := ReasonNoVendorAccepted
		if len(group.Skipped) > 0 {
			reasonCode = ReasonNoCapacity
		}
		reason, reasonName := s.reason(ctx, reasonCode)
		if err := s.repo.setExpiryReason(ctx, "booking_requests", q.Code, reason); err != nil {
			return err
		}
		return s.repo.addHistory(ctx, q.Code, nil, BRExpired, withReason(fmt.Sprintf("Every vendor up to priority %d expired or declined and no priority is left; request expired", current), reasonName), "", actor)
	}
	expires := s.now().Add(time.Duration(bidMin) * time.Minute)
	if q.ExpiryDatetime != nil && expires.After(*q.ExpiryDatetime) {
		expires = *q.ExpiryDatetime
	}
	if err := s.repo.setCurrentPriority(ctx, q.Code, group.Priority, actor); err != nil {
		return err
	}
	text := fmt.Sprintf("Nobody at priority %d accepted (declined or expired); priority %d: bids sent to %d vendor%s", current, group.Priority, len(group.CarrierCodes), plural(len(group.CarrierCodes)))
	if group.Priority == current {
		text = fmt.Sprintf("Offer not accepted (declined or expired); next carrier at priority %d", current)
	}
	if err := s.repo.addHistory(ctx, q.Code, nil, BRPendingBID, text, "", actor); err != nil {
		return err
	}
	return s.sendBids(ctx, q.Code, group, bidMin, expires, actor)
}

// closeRequest ends bidding on a request past its own deadline.
func (s *Service) closeRequest(ctx context.Context, q request) error {
	actor := basemodel.SystemUsername
	bids, err := s.repo.bidsOfRequest(ctx, q.Code, true)
	if err != nil {
		return err
	}
	accepted := []bid{}
	reason, reasonName := s.reason(ctx, ReasonDeadlinePassed)
	for _, b := range bids {
		switch deref(b.StatusCode) {
		case BBPending:
			b.StatusCode = ptr(BBExpired)
			if err := s.repo.saveBid(ctx, b, actor); err != nil {
				return err
			}
			if err := s.repo.setExpiryReason(ctx, "booking_bids", b.Code, reason); err != nil {
				return err
			}
			if err := s.addBidHistory(ctx, q.Code, b.Code, deref(b.VendorCode), BBExpired, withReason("Bid to %s expired when bidding closed", strings.ReplaceAll(reasonName, "%", "%%")), actor); err != nil {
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
		if err := s.repo.setExpiryReason(ctx, "booking_requests", q.Code, reason); err != nil {
			return err
		}
		return s.repo.addHistory(ctx, q.Code, nil, BRExpired, withReason("Bidding closed with no accepted bid; request expired", reasonName), "", actor)
	case deref(q.ApprovalMode) == ApprovalAutoLowestRate:
		rule, err := s.allocationRuleForRequest(ctx, q)
		if err != nil {
			return err
		}
		eligible := slices.DeleteFunc(accepted, func(b bid) bool { return checkRateCeiling(q, rule, bidAwardRate(q, b)) != nil })
		if len(eligible) >= intvOr(rule.MinAcceptedBids, 1) {
			sortByRank(eligible)
			_, err := s.approveLocked(ctx, q, eligible[0].Code, award{
				rule: rule, kind: allocationAuto, actor: actor, text: "approved automatically with the lowest rate when bidding closed",
			})
			return err
		}
	}
	if deref(q.ApprovalMode) != ApprovalManual {
		q.ApprovalMode = ptr(ApprovalManual)
		if err := s.repo.updateTerms(ctx, q, actor); err != nil {
			return err
		}
	}
	return s.repo.addHistory(ctx, q.Code, nil, deref(q.StatusCode), "Bidding closed; waiting for the dispatcher to approve", "", actor)
}

// ---- helpers ----

func dispatcherCode(ctx context.Context) *string {
	user, ok := middleware.AuthUserFromContext(ctx)
	if !ok || user.Role != rbac.RoleDispatcher {
		return nil
	}
	return &user.Code
}

func (s *Service) checkDispatcherOrigin(ctx context.Context, origin string, lock bool) error {
	dispatcher := dispatcherCode(ctx)
	if dispatcher == nil {
		return nil
	}
	allowed, err := s.repo.dispatcherAssignedOrigin(ctx, *dispatcher, origin, lock)
	if err == nil && !allowed {
		return errNotFound
	}
	return err
}

func (s *Service) checkCreateOrigin(ctx context.Context, origin string, lock bool) error {
	err := s.checkDispatcherOrigin(ctx, origin, lock)
	if err == errNotFound {
		return &Error{
			Status: http.StatusForbidden, Code: "FORBIDDEN",
			Message: "You can only create bookings from an active branch assigned to you.",
			Details: map[string]any{"originBranchCode": "choose an active branch assigned to you"},
		}
	}
	return err
}

func (s *Service) visibleRequest(ctx context.Context, code string) (BookingRequest, error) {
	if !codes.Validate(codes.BKR, code) {
		return BookingRequest{}, errNotFound
	}
	request, err := s.repo.requestView(ctx, code, dispatcherCode(ctx))
	if isNoRows(err) {
		return BookingRequest{}, errNotFound
	}
	return request, err
}

func (s *Service) lockRequest(ctx context.Context, code string) (request, error) {
	if !codes.Validate(codes.BKR, code) {
		return request{}, errNotFound
	}
	q, err := s.repo.getRequest(ctx, code, true)
	if isNoRows(err) {
		return request{}, errNotFound
	}
	if err != nil {
		return request{}, err
	}
	if err := s.checkDispatcherOrigin(ctx, deref(q.OriginBranchCode), true); err != nil {
		return request{}, err
	}
	return q, nil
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
	if q.ExpiryDatetime != nil && !q.ExpiryDatetime.After(s.now()) {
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
	b, err := s.repo.bidView(ctx, code, dispatcherCode(ctx))
	if err != nil {
		if isNoRows(err) {
			return BidActionResult{}, errNotFound
		}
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
