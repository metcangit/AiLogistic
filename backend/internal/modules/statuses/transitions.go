package statuses

import (
	"slices"
	"strings"
)

// transitions are the API contract's lifecycles (docs/booking). The booking module's state
// machine enforces them; bookings/statemachine_test.go checks the two stay identical.
var transitions = map[string]map[string][]string{
	TypeBookingRequest: {
		"BR_PENDING_BID":          {"BR_PENDING_APPROVAL", "BR_EXPIRED", "BR_CANCELLED"},
		"BR_PENDING_APPROVAL":     {"BR_VEHICLE_INFO_PENDING", "BR_REJECTED", "BR_EXPIRED", "BR_CANCELLED"},
		"BR_VEHICLE_INFO_PENDING": {"BR_CONFIRMED", "BR_CANCELLED"},
	},
	TypeBookingBid: {
		"BB_PENDING":  {"BB_ACCEPTED", "BB_REJECTED", "BB_EXPIRED", "BB_CANCELLED"},
		"BB_ACCEPTED": {"BB_APPROVED", "BB_REJECTED", "BB_CANCELLED"},
		"BB_APPROVED": {"BB_CONFIRMED", "BB_CANCELLED"},
	},
	TypeBookingChangeRequest: {
		"BCR_PENDING": {"BCR_APPROVED", "BCR_REJECTED"},
	},
}

// CanTransition checks the allowed directed transitions between status names.
func CanTransition(statusType, from, to string) bool {
	from = strings.ToUpper(strings.TrimSpace(from))
	to = strings.ToUpper(strings.TrimSpace(to))
	return slices.Contains(transitions[statusType][from], to)
}
