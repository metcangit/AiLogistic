package statuses

import "testing"

func TestCanTransition(t *testing.T) {
	for _, test := range []struct {
		statusType string
		from       string
		to         string
		want       bool
	}{
		{TypeBookingRequest, "BR_PENDING_BID", "BR_PENDING_APPROVAL", true},
		{TypeBookingRequest, "br_pending_approval", "br_vehicle_info_pending", true},
		{TypeBookingRequest, "BR_VEHICLE_INFO_PENDING", "BR_CONFIRMED", true},
		{TypeBookingRequest, "BR_PENDING_BID", "BR_CANCELLED", true},
		{TypeBookingRequest, "BR_PENDING_BID", "BR_CONFIRMED", false},
		{TypeBookingRequest, "BR_PENDING_BID", "BR_PENDING_BID", false},
		{TypeBookingRequest, "BR_CANCELLED", "BR_PENDING_BID", false},
		{TypeBookingBid, "BB_PENDING", "BB_ACCEPTED", true},
		{TypeBookingBid, "BB_ACCEPTED", "BB_APPROVED", true},
		{TypeBookingBid, "BB_APPROVED", "BB_CONFIRMED", true},
		{TypeBookingBid, "BB_CONFIRMED", "BB_CANCELLED", false},
		{TypeBookingChangeRequest, "BCR_PENDING", "BCR_APPROVED", true},
		{TypeBookingChangeRequest, "BCR_PENDING", "BCR_REJECTED", true},
		{TypeBookingChangeRequest, "BCR_APPROVED", "BCR_PENDING", false},
		{TypeBookingHistory, "CREATED", "UPDATED", false},
		{TypeBookingBid, "BR_PENDING_BID", "BR_PENDING_APPROVAL", false},
		{"UNKNOWN", "BR_PENDING_BID", "BR_PENDING_APPROVAL", false},
	} {
		t.Run(test.statusType+"/"+test.from+"/"+test.to, func(t *testing.T) {
			if got := CanTransition(test.statusType, test.from, test.to); got != test.want {
				t.Errorf("CanTransition = %t, want %t", got, test.want)
			}
		})
	}
}
