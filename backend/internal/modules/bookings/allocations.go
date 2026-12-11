package bookings

import (
	"context"
	"net/http"
	"slices"
	"sort"
	"strings"
	"time"

	"logistics/internal/shared/basemodel"
	"logistics/internal/shared/money"
)

const (
	allocationAuto     = "AUTO"
	allocationManual   = "MANUAL"
	allocationFallback = "FALLBACK"
)

type BidAllocation struct {
	basemodel.Model
	BookingRequestCode *string     `json:"bookingRequestCode"`
	BookingBidCode     *string     `json:"bookingBidCode"`
	AllocationRuleCode *string     `json:"allocationRuleCode"`
	AllocationType     *string     `json:"allocationType"`
	RankAtAward        *int        `json:"rankAtAward"`
	Rate               *money.Rate `json:"rate"`
	BaseRate           *money.Rate `json:"baseRate"`
	IsOverride         *bool       `json:"isOverride"`
	Remarks            *string     `json:"remarks"`
	AllocatedBy        *string     `json:"allocatedBy"`
	AllocatedAt        *time.Time  `json:"allocatedAt"`
	Status             *string     `json:"status"`
}

type award struct {
	rule              AllocationRule
	kind, actor, text string
	remarks           string
}

func (s *Service) ListAllocations(ctx context.Context, code string) ([]BidAllocation, error) {
	if _, err := s.visibleRequest(ctx, code); err != nil {
		return nil, err
	}
	return s.repo.listAllocations(ctx, code)
}

func checkRateCeiling(q request, rule AllocationRule, rate *money.Rate) error {
	if rule.RateCeilingPercent == nil || rate == nil || q.BaseRate == nil {
		return nil
	}
	ceiling := q.BaseRate.Mul(rule.RateCeilingPercent.Decimal).Shift(-2)
	if rate.GreaterThan(ceiling) {
		return refused(http.StatusUnprocessableEntity, "RATE_ABOVE_CEILING", "The rate is above the allocation rule's ceiling.")
	}
	return nil
}

func acceptedBids(bids []bid) []bid {
	var accepted []bid
	for _, b := range bids {
		if deref(b.StatusCode) == BBAccepted {
			accepted = append(accepted, b)
		}
	}
	return accepted
}

func sortByRank(bids []bid) {
	sort.SliceStable(bids, func(i, j int) bool {
		return intvOr(bids[i].Rank, 1<<30) < intvOr(bids[j].Rank, 1<<30)
	})
}

func (s *Service) tryFirstAcceptAward(ctx context.Context, q request, rule AllocationRule) (BidActionResult, error) {
	if deref(q.ApprovalMode) != ApprovalAutoFirstAccept {
		return BidActionResult{}, nil
	}
	bids, err := s.repo.bidsOfRequest(ctx, q.Code, false)
	if err != nil {
		return BidActionResult{}, err
	}
	accepted := acceptedBids(bids)
	if len(accepted) < intvOr(rule.MinAcceptedBids, 1) {
		return BidActionResult{}, nil
	}
	sort.SliceStable(accepted, func(i, j int) bool {
		return timev(accepted[i].RespondedAt).Before(timev(accepted[j].RespondedAt))
	})
	for _, b := range accepted {
		if err := checkRateCeiling(q, rule, b.Rate); err != nil {
			continue
		}
		rejected, err := s.approveLocked(ctx, q, b.Code, award{
			rule: rule, kind: allocationAuto, actor: basemodel.SystemUsername, text: "approved automatically as the first eligible vendor to accept",
		})
		return BidActionResult{AutoApproved: err == nil, RejectedBidCodes: rejected}, err
	}
	return BidActionResult{}, nil
}

func bidAwardRate(q request, b bid) *money.Rate {
	if b.Rate == nil && deref(q.BidMode) == ModeAcceptOnly {
		return q.BaseRate
	}
	return b.Rate
}

func (s *Service) writeAward(ctx context.Context, q request, winner bid, decision award, now time.Time) error {
	return s.repo.insertAllocation(ctx, BidAllocation{
		BookingRequestCode: &q.Code, BookingBidCode: &winner.Code, AllocationRuleCode: &decision.rule.Code,
		AllocationType: &decision.kind, RankAtAward: winner.Rank, Rate: bidAwardRate(q, winner), BaseRate: q.BaseRate,
		IsOverride: ptr(decision.kind == allocationManual && winner.Rank != nil && *winner.Rank != 1),
		Remarks:    nonEmpty(decision.remarks), AllocatedBy: nonEmpty(decision.actor), AllocatedAt: &now,
	})
}

// fallbackAllocation runs with the request locked, in the same transaction as the replacement award.
func (s *Service) fallbackAllocation(ctx context.Context, q request) error {
	active, err := s.repo.activeAllocation(ctx, q.Code)
	if err != nil {
		return err
	}
	rule, err := s.repo.allocationRule(ctx, deref(active.AllocationRuleCode))
	if err != nil || !isTrue(rule.FallbackToNextRanked) {
		return err
	}
	bids, err := s.repo.bidsOfRequest(ctx, q.Code, true)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(bids, func(b bid) bool { return b.Code == deref(active.BookingBidCode) })
	if i < 0 || deref(bids[i].StatusCode) != BBApproved {
		return invalidTransition("The active allocation has no approved bid.", deref(q.StatusCode))
	}
	actor := basemodel.SystemUsername
	expired := bids[i]
	expired.StatusCode, expired.IsApproved = ptr(BBExpired), ptr(false)
	if err := s.repo.saveBid(ctx, expired, actor); err != nil {
		return err
	}
	reason, reasonName := s.reason(ctx, ReasonVehicleDetailsMiss)
	if err := s.repo.setExpiryReason(ctx, "booking_bids", expired.Code, reason); err != nil {
		return err
	}
	if err := s.repo.supersedeAllocation(ctx, q.Code, actor); err != nil {
		return err
	}
	if err := s.addBidHistory(ctx, q.Code, expired.Code, deref(expired.VendorCode), BBExpired,
		withReason("Vehicle details were overdue for %s; allocation superseded", strings.ReplaceAll(reasonName, "%", "%%")), actor); err != nil {
		return err
	}

	// Losing offers retain their award-time rank when the winner is approved.
	sortByRank(bids)
	for _, b := range bids {
		if b.Code == expired.Code || b.Rank == nil || b.RespondedAt == nil || isTrue(b.IsApproved) ||
			deref(b.StatusCode) != BBRejected || checkRateCeiling(q, rule, b.Rate) != nil {
			continue
		}
		_, err := s.approveLocked(ctx, q, b.Code, award{
			rule: rule, kind: allocationFallback, actor: actor, text: "approved automatically as the next ranked vendor",
		})
		return err
	}
	if err := s.repo.setRequestStatus(ctx, q.Code, BRExpired, actor, nil); err != nil {
		return err
	}
	if err := s.repo.setExpiryReason(ctx, "booking_requests", q.Code, reason); err != nil {
		return err
	}
	return s.repo.addHistory(ctx, q.Code, nil, BRExpired, withReason("Vehicle details were overdue and no eligible backup offer remained", reasonName), "", actor)
}
