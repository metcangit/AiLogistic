package codes

import (
	"regexp"
	"strings"
)

// Prefixes for every table's code, as listed in CLAUDE.md.
const (
	USR = "USR" // users
	RTK = "RTK" // refresh_tokens
	CTY = "CTY" // cities
	BRN = "BRN" // branches
	UBR = "UBR" // user_branches
	ADR = "ADR" // addresses
	STS = "STS" // statuses
	CAR = "CAR" // carriers
	VTY = "VTY" // vehicle_types
	VEH = "VEH" // vehicles
	VCP = "VCP" // vehicle_capacities
	BPR = "BPR" // bid_priorities
	BAC = "BAC" // bid_allocation_criteria
	BAR = "BAR" // bid_allocation_rules
	BBA = "BBA" // booking_bid_allocations
	BTY = "BTY" // booking_types
	BCF = "BCF" // booking_config_fields
	BKR = "BKR" // booking_requests
	BID = "BID" // booking_bids
	BBR = "BBR" // booking_bid_responses
	BCR = "BCR" // booking_change_requests
	BHS = "BHS" // booking_histories
	IDK = "IDK" // idempotency_keys
)

var prefixes = map[string]struct{}{
	USR: {}, RTK: {}, CTY: {}, BRN: {}, UBR: {}, ADR: {}, STS: {},
	CAR: {}, VTY: {}, VEH: {}, VCP: {}, BPR: {}, BAC: {}, BAR: {}, BBA: {},
	BTY: {}, BCF: {}, BKR: {}, BID: {}, BBR: {}, BCR: {}, BHS: {}, IDK: {},
}

// digits accepts ASCII digits only, at least six of them.
var digits = regexp.MustCompile(`^[0-9]{6,}$`)

// Validate reports whether code has the given known prefix and at least six digits.
func Validate(prefix, code string) bool {
	if _, known := prefixes[prefix]; !known {
		return false
	}
	suffix, ok := strings.CutPrefix(code, prefix+"-")
	return ok && digits.MatchString(suffix)
}
