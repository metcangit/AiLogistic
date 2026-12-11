package bookings

import "slices"

// The only allowed moves. Every status change goes through checkRequestMove or checkBidMove,
// so these maps are the single place the rules live (and the table-driven test covers each pair).
var requestMoves = map[string][]string{
	BRPendingAllocation:  {BRVehicleInfoPending, BRConfirmed, BRCancelled},
	BRPendingBID:         {BRPendingApproval, BRExpired, BRCancelled},
	BRPendingApproval:    {BRVehicleInfoPending, BRRejected, BRExpired, BRCancelled},
	BRVehicleInfoPending: {BRConfirmed, BRCancelled},
}

var bidMoves = map[string][]string{
	BBPending:  {BBAccepted, BBRejected, BBExpired, BBCancelled},
	BBAccepted: {BBApproved, BBRejected, BBCancelled},
	BBApproved: {BBConfirmed, BBCancelled},
}

func canMoveRequest(from, to string) bool { return slices.Contains(requestMoves[from], to) }
func canMoveBid(from, to string) bool     { return slices.Contains(bidMoves[from], to) }

func isOpenRequest(status string) bool {
	return status == BRPendingBID || status == BRPendingApproval
}

var closedRequestStatuses = []string{BRRejected, BRExpired, BRCancelled}
var closedBidStatuses = []string{BBRejected, BBExpired, BBCancelled}
