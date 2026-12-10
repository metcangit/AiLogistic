package bidpriorities

import "logistics/internal/shared/basemodel"

// Allocation criteria types (rows of bid_allocation_criteria).
const (
	CriteriaLaneMatch     = "LANE_MATCH"
	CriteriaPriorityOrder = "PRIORITY_ORDER"
)

// BidPriority says a carrier is asked first (low number) or later (high number) for a lane.
// Several carriers may share a priority; they are all asked at the same time.
type BidPriority struct {
	basemodel.Model
	OriginBranchCode      *string `json:"originBranchCode"`
	DestinationBranchCode *string `json:"destinationBranchCode"`
	VehicleTypeCode       *string `json:"vehicleTypeCode"`
	CarrierCode           *string `json:"carrierCode"`
	Priority              *int    `json:"priority"`
	IsActive              *bool   `json:"isActive"`
}

// Criteria is one row of the allocation configuration.
type Criteria struct {
	basemodel.Model
	CriteriaType *string `json:"criteriaType"`
	Name         *string `json:"name"`
	Description  *string `json:"description"`
	Sequence     *int    `json:"sequence"`
	IsActive     *bool   `json:"isActive"`
}

type PriorityInput struct {
	OriginBranchCode      string `json:"originBranchCode"`
	DestinationBranchCode string `json:"destinationBranchCode"`
	VehicleTypeCode       string `json:"vehicleTypeCode"`
	CarrierCode           string `json:"carrierCode"`
	Priority              int    `json:"priority"`
}

type PriorityUpdate struct {
	Priority *int  `json:"priority"`
	IsActive *bool `json:"isActive"`
}

type CriteriaUpdate struct {
	Sequence *int  `json:"sequence"`
	IsActive *bool `json:"isActive"`
}

type PriorityFilter struct {
	OriginBranchCode, DestinationBranchCode, VehicleTypeCode, CarrierCode string
}

// Query asks for the next group of carriers to send bids to.
type Query struct {
	OriginBranchCode      string
	DestinationBranchCode string
	VehicleTypeCode       string
	AfterPriority         int      // 0 for the first group, else the priority just tried
	ExcludeCarriers       []string // carriers that already have a bid on the request
}

// Group is the carriers sharing one priority.
type Group struct {
	Priority     int
	CarrierCodes []string
}
