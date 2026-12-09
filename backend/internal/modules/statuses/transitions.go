package statuses

import (
	"slices"
	"strings"
)

var transitions = map[string]map[string][]string{
	TypeBookingRequest: {
		"DRAFT":   {"OPEN"},
		"OPEN":    {"AWARDED", "CANCELLED"},
		"AWARDED": {"COMPLETED"},
	},
	TypeBookingBid: {
		"SUBMITTED": {"ACCEPTED", "REJECTED", "WITHDRAWN"},
	},
	TypeBookingChangeRequest: {
		"PENDING": {"APPROVED", "REJECTED"},
	},
}

// CanTransition checks the allowed directed transitions between status names.
func CanTransition(statusType, from, to string) bool {
	from = strings.ToUpper(strings.TrimSpace(from))
	to = strings.ToUpper(strings.TrimSpace(to))
	return slices.Contains(transitions[statusType][from], to)
}
