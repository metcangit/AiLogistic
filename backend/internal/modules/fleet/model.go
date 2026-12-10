package fleet

import (
	"encoding/json"

	"logistics/internal/shared/basemodel"
)

// Every struct embeds basemodel.Model (id, code, created_by, updated_by, created_at, updated_at).
// JSON follows the booking API contract (camelCase).

type VehicleType struct {
	basemodel.Model
	Name        *string `json:"name"`
	Description *string `json:"description"`
	IsActive    *bool   `json:"isActive"`
}

type Carrier struct {
	basemodel.Model
	Name             *string  `json:"name"`
	ContactName      *string  `json:"contactName"`
	ContactPhone     *string  `json:"contactPhone"`
	ContactEmail     *string  `json:"contactEmail"`
	BackupEmail      *string  `json:"backupEmail"`
	AddressCode      *string  `json:"addressCode"`
	VehicleTypeCodes []string `json:"vehicleTypeCodes"`
	BranchCodes      []string `json:"branchCodes"`
	IsActive         *bool    `json:"isActive"`
}

// Vehicle belongs to a carrier through CarrierCode. Length and breadth are in metres, capacity in tonnes.
type Vehicle struct {
	basemodel.Model
	RegistrationNumber *string  `json:"registrationNumber"`
	VehicleTypeCode    *string  `json:"vehicleTypeCode"`
	CarrierCode        *string  `json:"carrierCode"`
	Length             *float64 `json:"length"`
	Breadth            *float64 `json:"breadth"`
	Capacity           *float64 `json:"capacity"`
	TrailerNumbers     []string `json:"trailerNumbers"`
	IsActive           *bool    `json:"isActive"`
}

// FieldExecutive (a driver) is a user with user_type FIELD_EXECUTIVE; carrierCode says which carrier it drives for.
type FieldExecutive struct {
	basemodel.Model
	Username      string  `json:"username"`
	Email         string  `json:"email"`
	Name          *string `json:"name"`
	Phone         *string `json:"phone"`
	LicenseNumber *string `json:"licenseNumber"`
	CarrierCode   *string `json:"carrierCode"`
	IsActive      *bool   `json:"isActive"`
}

// VendorAccount is a vendor user who signs in to answer the carrier's bids (a view of users, not a table).
type VendorAccount struct {
	Code     string  `json:"code"`
	Username string  `json:"username"`
	FullName *string `json:"fullName"`
}

type CarrierDetail struct {
	Carrier
	Vehicles        []Vehicle        `json:"vehicles"`
	FieldExecutives []FieldExecutive `json:"fieldExecutives"`
	Users           []VendorAccount  `json:"users"`
}

type VehicleTypeInput struct {
	Name        string  `json:"name"`
	Description *string `json:"description"`
}

// VehicleTypePatch changes a vehicle type; fields left out stay as they are. A description set to null or "" is cleared.
type VehicleTypePatch struct {
	Name        *string          `json:"name"`
	Description optional[string] `json:"description"`
	IsActive    *bool            `json:"isActive"`
}

type CarrierInput struct {
	Name             string   `json:"name"`
	ContactName      *string  `json:"contactName"`
	ContactPhone     *string  `json:"contactPhone"`
	ContactEmail     *string  `json:"contactEmail"`
	BackupEmail      *string  `json:"backupEmail"`
	VehicleTypeCodes []string `json:"vehicleTypeCodes"`
	BranchCodes      []string `json:"branchCodes"`
}

type VehicleInput struct {
	RegistrationNumber string   `json:"registrationNumber"`
	VehicleTypeCode    string   `json:"vehicleTypeCode"`
	Length             *float64 `json:"length"`
	Breadth            *float64 `json:"breadth"`
	Capacity           *float64 `json:"capacity"`
	TrailerNumbers     []string `json:"trailerNumbers"`
}

// optional is a JSON field that can be left out, set to a value, or set to null (to clear it).
type optional[T any] struct {
	Set   bool
	Value *T
}

func (o *optional[T]) UnmarshalJSON(b []byte) error {
	o.Set = true
	if string(b) == "null" {
		o.Value = nil
		return nil
	}
	var v T
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	o.Value = &v
	return nil
}

// CarrierPatch changes a carrier; fields left out stay as they are. Contact fields set to null or "" are cleared.
// Vehicle types and branches replace the lists (an empty list means no limit).
type CarrierPatch struct {
	Name             *string          `json:"name"`
	ContactName      optional[string] `json:"contactName"`
	ContactPhone     optional[string] `json:"contactPhone"`
	ContactEmail     optional[string] `json:"contactEmail"`
	BackupEmail      optional[string] `json:"backupEmail"`
	VehicleTypeCodes *[]string        `json:"vehicleTypeCodes"`
	BranchCodes      *[]string        `json:"branchCodes"`
	IsActive         *bool            `json:"isActive"`
}

// VehiclePatch changes a vehicle; fields left out stay as they are. Size and capacity set to null are cleared.
type VehiclePatch struct {
	RegistrationNumber *string           `json:"registrationNumber"`
	VehicleTypeCode    *string           `json:"vehicleTypeCode"`
	Length             optional[float64] `json:"length"`
	Breadth            optional[float64] `json:"breadth"`
	Capacity           optional[float64] `json:"capacity"`
	TrailerNumbers     *[]string         `json:"trailerNumbers"`
	IsActive           *bool             `json:"isActive"`
}
