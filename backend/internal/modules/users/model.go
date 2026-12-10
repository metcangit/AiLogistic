package users

import (
	"encoding/json"

	"logistics/internal/shared/basemodel"
)

// User types. A field executive is what used to be a carrier driver.
const (
	TypeOfficeStaff    = "OFFICE_STAFF"
	TypeFieldExecutive = "FIELD_EXECUTIVE"
	TypeVendor         = "VENDOR"
	TypeCustomer       = "CUSTOMER"
)

var userTypes = []string{TypeOfficeStaff, TypeFieldExecutive, TypeVendor, TypeCustomer}

type User struct {
	basemodel.Model
	Username      string  `json:"username"`
	Email         string  `json:"email"`
	PasswordHash  string  `json:"-"`
	FullName      string  `json:"full_name"`
	Role          string  `json:"role"`
	UserType      *string `json:"userType"`
	IsActive      bool    `json:"is_active"`
	BranchCode    *string `json:"branchCode"` // home branch: the default row of user_branches
	CarrierCode   *string `json:"carrierCode"`
	Phone         *string `json:"phone"`
	LicenseNumber *string `json:"licenseNumber"`
}

type CreateUserInput struct {
	Username      string  `json:"username"`
	Email         string  `json:"email"`
	Password      string  `json:"password"`
	FullName      string  `json:"full_name"`
	Role          string  `json:"role"`
	UserType      *string `json:"userType"`
	CarrierCode   *string `json:"carrierCode"`
	Phone         *string `json:"phone"`
	LicenseNumber *string `json:"licenseNumber"`
}

type UpdateUserInput struct {
	Username      *string          `json:"username"`
	Email         *string          `json:"email"`
	Password      *string          `json:"password"`
	FullName      *string          `json:"full_name"`
	Role          *string          `json:"role"`
	UserType      *string          `json:"userType"`
	IsActive      *bool            `json:"is_active"`
	CarrierCode   CarrierCodePatch `json:"carrierCode"`
	Phone         *string          `json:"phone"`
	LicenseNumber *string          `json:"licenseNumber"`
}

// CarrierCodePatch distinguishes an omitted code from an explicit null.
type CarrierCodePatch struct {
	Present bool
	Value   *string
}

func (p *CarrierCodePatch) UnmarshalJSON(data []byte) error {
	p.Present = true
	return json.Unmarshal(data, &p.Value)
}

type UserChanges struct {
	Username      *string
	Email         *string
	PasswordHash  *string
	FullName      *string
	Role          *string
	UserType      *string
	IsActive      *bool
	CarrierCode   CarrierCodePatch
	Phone         *string
	LicenseNumber *string
}

type UserPage struct {
	Users  []User `json:"users"`
	Total  int64  `json:"total"`
	Limit  int    `json:"limit"`
	Offset int    `json:"offset"`
}
