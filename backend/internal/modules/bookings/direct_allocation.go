package bookings

import (
	"context"
	"net/http"
	"slices"
	"time"

	"logistics/internal/modules/bidpriorities"
	"logistics/internal/shared/basemodel"
	"logistics/internal/shared/codes"
)

type AllocationCarrier struct {
	Code string  `json:"code"`
	Name *string `json:"name"`
}

type AssignCarrierInput struct {
	CarrierCode string `json:"carrierCode"`
}

func (s *Service) allocationCarriers(ctx context.Context, q request) ([]string, error) {
	group, _, err := s.allocator.NextGroup(ctx, bidpriorities.Query{
		OriginBranchCode: deref(q.OriginBranchCode), DestinationBranchCode: deref(q.DestinationBranchCode),
		VehicleTypeCode: deref(q.VehicleTypeCode), PickupAt: timev(q.AppointmentTime), BroadcastMode: bidpriorities.BroadcastAllAtOnce,
	})
	return group.CarrierCodes, err
}

func (s *Service) DirectAllocationCarriers(ctx context.Context, code string) ([]AllocationCarrier, error) {
	q, err := s.visibleRequest(ctx, code)
	if err != nil {
		return nil, err
	}
	if deref(q.StatusCode) != BRPendingAllocation {
		return nil, invalidTransition("This booking is not waiting for a carrier assignment.", deref(q.StatusCode))
	}
	carriers, err := s.allocationCarriers(ctx, request{
		OriginBranchCode: q.OriginBranchCode, DestinationBranchCode: q.DestinationBranchCode,
		VehicleTypeCode: q.VehicleTypeCode, AppointmentTime: q.AppointmentTime,
	})
	if err != nil {
		return nil, err
	}
	return s.repo.allocationCarrierNames(ctx, carriers)
}

func (s *Service) AssignCarrier(ctx context.Context, code string, in AssignCarrierInput) (BookingRequest, error) {
	if !codes.Validate(codes.CAR, in.CarrierCode) {
		return BookingRequest{}, validation("Choose a carrier.", map[string]any{"carrierCode": "choose a valid carrier"})
	}
	actor := basemodel.Actor(ctx)
	err := s.repo.inTx(ctx, func(ctx context.Context) error {
		q, err := s.lockRequest(ctx, code)
		if err != nil {
			return err
		}
		if deref(q.StatusCode) != BRPendingAllocation {
			return invalidTransition("This booking is not waiting for a carrier assignment.", deref(q.StatusCode))
		}
		// Lock the carrier before checking availability so two direct assignments cannot consume the same capacity.
		if err := s.repo.lockAssignmentCarrier(ctx, in.CarrierCode); isNoRows(err) {
			return carrierNotEligible()
		} else if err != nil {
			return err
		}
		carriers, err := s.allocationCarriers(ctx, q)
		if err != nil {
			return err
		}
		if !slices.Contains(carriers, in.CarrierCode) {
			return carrierNotEligible()
		}
		rule, err := s.allocationRuleForRequest(ctx, q)
		if err != nil {
			return err
		}
		now := s.now()
		assignment, err := s.repo.insertApprovedAssignment(ctx, q, in.CarrierCode, actor, now)
		if err != nil {
			return err
		}
		if err := s.writeAward(ctx, q, assignment, award{rule: rule, kind: allocationManual, actor: actor}, now); err != nil {
			return err
		}
		next := BRConfirmed
		var due *time.Time
		if q.VehicleDetailsRequired == nil || *q.VehicleDetailsRequired {
			next = BRVehicleInfoPending
			due = ptrTime(now.Add(time.Duration(intvOr(q.VehicleDetailsDueHours, s.cfg.VehicleInfoHours)) * time.Hour))
		} else {
			assignment.StatusCode = ptr(BBConfirmed)
			if err := s.repo.saveBid(ctx, assignment, actor); err != nil {
				return err
			}
		}
		if err := s.repo.setRequestStatus(ctx, q.Code, next, actor, due); err != nil {
			return err
		}
		return s.addBidHistory(ctx, q.Code, assignment.Code, in.CarrierCode, next, "%s assigned directly without bidding", actor)
	})
	if err != nil {
		return BookingRequest{}, err
	}
	return s.GetRequest(ctx, code)
}

func carrierNotEligible() error {
	return refused(http.StatusUnprocessableEntity, "CARRIER_NOT_ELIGIBLE", "Choose a carrier eligible for this lane, vehicle type, and pickup date.")
}
