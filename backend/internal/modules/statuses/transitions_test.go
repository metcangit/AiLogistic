package statuses

import "testing"

func TestCanTransition(t *testing.T) {
	for _, test := range []struct {
		statusType string
		from       string
		to         string
		want       bool
	}{
		{TypeBookingRequest, "DRAFT", "OPEN", true},
		{TypeBookingRequest, "open", "awarded", true},
		{TypeBookingRequest, "AWARDED", "COMPLETED", true},
		{TypeBookingRequest, "OPEN", "CANCELLED", true},
		{TypeBookingRequest, "DRAFT", "AWARDED", false},
		{TypeBookingRequest, "OPEN", "OPEN", false},
		{TypeBookingRequest, "CANCELLED", "OPEN", false},
		{TypeBookingBid, "SUBMITTED", "ACCEPTED", true},
		{TypeBookingBid, "SUBMITTED", "REJECTED", true},
		{TypeBookingBid, "SUBMITTED", "WITHDRAWN", true},
		{TypeBookingBid, "ACCEPTED", "WITHDRAWN", false},
		{TypeBookingChangeRequest, "PENDING", "APPROVED", true},
		{TypeBookingChangeRequest, "PENDING", "REJECTED", true},
		{TypeBookingChangeRequest, "APPROVED", "PENDING", false},
		{TypeBookingHistory, "CREATED", "UPDATED", false},
		{TypeBookingBid, "DRAFT", "OPEN", false},
		{"UNKNOWN", "DRAFT", "OPEN", false},
	} {
		t.Run(test.statusType+"/"+test.from+"/"+test.to, func(t *testing.T) {
			if got := CanTransition(test.statusType, test.from, test.to); got != test.want {
				t.Errorf("CanTransition = %t, want %t", got, test.want)
			}
		})
	}
}
