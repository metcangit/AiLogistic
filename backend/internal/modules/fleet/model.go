package fleet

import (
	"time"

	"logistics/internal/shared/basemodel"
)

// fleetModel carries the shared audit columns. JSON follows the booking API contract (camelCase).
type fleetModel struct {
	basemodel.Base
	ID string `json:"-"`
}

type VehicleType struct {
	fleetModel
	Name        *string `json:"name"`
	Description *string `json:"description"`
	IsActive    *bool   `json:"isActive"`
}

type Carrier struct {
	fleetModel
	Name         *string `json:"name"`
	ContactName  *string `json:"contactName"`
	ContactPhone *string `json:"contactPhone"`
	ContactEmail *string `json:"contactEmail"`
	AddressCode  *string `json:"addressCode"`
	IsActive     *bool   `json:"isActive"`
}

type Vehicle struct {
	fleetModel
	RegistrationNumber *string `json:"registrationNumber"`
	VehicleTypeCode    *string `json:"vehicleType"`
	CarrierCode        *string `json:"carrierCode"`
	IsActive           *bool   `json:"isActive"`
}

type Driver struct {
	fleetModel
	Name          *string `json:"name"`
	Phone         *string `json:"phone"`
	LicenseNumber *string `json:"licenseNumber"`
	CarrierCode   *string `json:"carrierCode"`
	IsActive      *bool   `json:"isActive"`
}

// CarrierUser links a vendor account to the carrier it acts for.
type CarrierUser struct {
	Code        string    `json:"code"`
	CarrierCode string    `json:"carrierCode"`
	UserCode    string    `json:"userCode"`
	Username    *string   `json:"username"`
	FullName    *string   `json:"fullName"`
	CreatedAt   time.Time `json:"createdAt"`
}

type CarrierDetail struct {
	Carrier
	Vehicles []Vehicle     `json:"vehicles"`
	Drivers  []Driver      `json:"drivers"`
	Users    []CarrierUser `json:"users"`
}

type VehicleTypeInput struct {
	Name        string  `json:"name"`
	Description *string `json:"description"`
}

type CarrierInput struct {
	Name         string  `json:"name"`
	ContactName  *string `json:"contactName"`
	ContactPhone *string `json:"contactPhone"`
	ContactEmail *string `json:"contactEmail"`
}

type VehicleInput struct {
	RegistrationNumber string `json:"registrationNumber"`
	VehicleTypeCode    string `json:"vehicleType"`
}

type DriverInput struct {
	Name          string  `json:"name"`
	Phone         *string `json:"phone"`
	LicenseNumber *string `json:"licenseNumber"`
}
