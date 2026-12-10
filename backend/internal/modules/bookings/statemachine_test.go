package bookings

import (
	"slices"
	"testing"

	"logistics/internal/modules/statuses"
	"logistics/internal/shared/money"
)

// Every pair of statuses: allowed exactly when the contract's transition tables list it.
func TestTransitionTables(t *testing.T) {
	requestStatuses := []string{BRPendingBID, BRPendingApproval, BRVehicleInfoPending, BRConfirmed, BRRejected, BRExpired, BRCancelled}
	allowedRequest := map[[2]string]bool{
		{BRPendingBID, BRPendingApproval}: true, {BRPendingBID, BRExpired}: true, {BRPendingBID, BRCancelled}: true,
		{BRPendingApproval, BRVehicleInfoPending}: true, {BRPendingApproval, BRRejected}: true, {BRPendingApproval, BRExpired}: true,
		{BRPendingApproval, BRCancelled}: true, {BRVehicleInfoPending, BRConfirmed}: true, {BRVehicleInfoPending, BRCancelled}: true,
	}
	for _, from := range requestStatuses {
		for _, to := range requestStatuses {
			if got, want := canMoveRequest(from, to), allowedRequest[[2]string{from, to}]; got != want {
				t.Errorf("request %s -> %s: got %v, want %v", from, to, got, want)
			}
		}
	}
	bidStatuses := []string{BBPending, BBAccepted, BBApproved, BBConfirmed, BBRejected, BBExpired, BBCancelled}
	allowedBid := map[[2]string]bool{
		{BBPending, BBAccepted}: true, {BBPending, BBRejected}: true, {BBPending, BBExpired}: true, {BBPending, BBCancelled}: true,
		{BBAccepted, BBApproved}: true, {BBAccepted, BBRejected}: true, {BBAccepted, BBCancelled}: true,
		{BBApproved, BBConfirmed}: true, {BBApproved, BBCancelled}: true,
	}
	for _, from := range bidStatuses {
		for _, to := range bidStatuses {
			if got, want := canMoveBid(from, to), allowedBid[[2]string{from, to}]; got != want {
				t.Errorf("bid %s -> %s: got %v, want %v", from, to, got, want)
			}
		}
	}
	terminal := []string{BRConfirmed, BRRejected, BRExpired, BRCancelled, BBConfirmed, BBRejected, BBExpired, BBCancelled}
	for _, s := range terminal {
		if len(requestMoves[s]) > 0 || len(bidMoves[s]) > 0 {
			t.Errorf("%s must be terminal", s)
		}
	}
	if !slices.Equal(closedRequestStatuses, []string{BRRejected, BRExpired, BRCancelled}) {
		t.Error("closed request statuses changed")
	}
}

func TestINR(t *testing.T) {
	for in, want := range map[string]string{"0": "₹0", "999": "₹999", "1000": "₹1,000", "38900": "₹38,900", "123456": "₹1,23,456", "12345678.5": "₹1,23,45,678.50", "0.07": "₹0.07"} {
		if got := inr(money.MustRate(in)); got != want {
			t.Errorf("inr(%v) = %q, want %q", in, got, want)
		}
	}
}

// The statuses module publishes the same lifecycles; both must agree on every pair.
func TestStateMachineMatchesStatusesModule(t *testing.T) {
	check := func(statusType string, all []string, can func(string, string) bool) {
		for _, from := range all {
			for _, to := range all {
				if got, want := statuses.CanTransition(statusType, from, to), can(from, to); got != want {
					t.Errorf("%s %s -> %s: statuses module %t, booking state machine %t", statusType, from, to, got, want)
				}
			}
		}
	}
	check(statuses.TypeBookingRequest, []string{BRPendingBID, BRPendingApproval, BRVehicleInfoPending, BRConfirmed, BRRejected, BRExpired, BRCancelled}, canMoveRequest)
	check(statuses.TypeBookingBid, []string{BBPending, BBAccepted, BBApproved, BBConfirmed, BBRejected, BBExpired, BBCancelled}, canMoveBid)
}
