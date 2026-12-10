// Package vehiclecapacities records how many vehicles of a type each carrier can give between two dates.
// It stands on its own so any module can read capacity through Service.
package vehiclecapacities

import "logistics/internal/shared/basemodel"

// MaxCount bounds one entry, to catch typing mistakes.
const MaxCount = 10000

// Capacity is one row of vehicle_capacities. Dates are YYYY-MM-DD and both ends are included.
type Capacity struct {
	basemodel.Model
	CarrierCode     *string `json:"carrierCode"`
	VehicleTypeCode *string `json:"vehicleTypeCode"`
	FromDate        *string `json:"fromDate"`
	ToDate          *string `json:"toDate"`
	Count           *int    `json:"count"`
	IsActive        *bool   `json:"isActive"`
	// Names are joined in for display; they are not columns of this table.
	CarrierName     *string `json:"carrierName"`
	VehicleTypeName *string `json:"vehicleTypeName"`
}

// Input is the body of a create or an update. CarrierCode may be left out by a vendor, and cannot change.
type Input struct {
	CarrierCode     string `json:"carrierCode"`
	VehicleTypeCode string `json:"vehicleTypeCode"`
	FromDate        string `json:"fromDate"`
	ToDate          string `json:"toDate"`
	Count           int    `json:"count"`
}

// Filter narrows a list. From and To keep entries that overlap that range.
type Filter struct {
	CarrierCode     string
	VehicleTypeCode string
	From            string
	To              string
	IncludePast     bool // also return entries whose to_date is already over
}

// Caller is who is asking; carrier users only ever reach their own carrier's entries.
type Caller struct {
	UserCode string
	Role     string
}
