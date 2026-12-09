package users

import (
	"encoding/json"

	"logistics/internal/shared/basemodel"
)

type User struct {
	basemodel.Base
	ID           string  `json:"-"`
	Username     string  `json:"username"`
	Email        string  `json:"email"`
	PasswordHash string  `json:"-"`
	FullName     string  `json:"full_name"`
	Role         string  `json:"role"`
	IsActive     bool    `json:"is_active"`
	CityCode     *string `json:"city_code"`
	CarrierCode  *string `json:"carrierCode"`
}

type CreateUserInput struct {
	Username    string  `json:"username"`
	Email       string  `json:"email"`
	Password    string  `json:"password"`
	FullName    string  `json:"full_name"`
	Role        string  `json:"role"`
	CarrierCode *string `json:"carrierCode"`
}

type UpdateUserInput struct {
	Username    *string          `json:"username"`
	Email       *string          `json:"email"`
	Password    *string          `json:"password"`
	FullName    *string          `json:"full_name"`
	Role        *string          `json:"role"`
	IsActive    *bool            `json:"is_active"`
	CarrierCode CarrierCodePatch `json:"carrierCode"`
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
	Username     *string
	Email        *string
	PasswordHash *string
	FullName     *string
	Role         *string
	IsActive     *bool
	CarrierCode  CarrierCodePatch
}

type UserPage struct {
	Users  []User `json:"users"`
	Total  int64  `json:"total"`
	Limit  int    `json:"limit"`
	Offset int    `json:"offset"`
}
