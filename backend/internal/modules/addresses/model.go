package addresses

import (
	"time"

	"logistics/internal/shared/basemodel"
)

type Address struct {
	basemodel.Base
	ID        string     `json:"-"`
	Line1     *string    `json:"line1"`
	Line2     *string    `json:"line2"`
	Landmark  *string    `json:"landmark"`
	CityCode  *string    `json:"cityCode"`
	Pincode   *string    `json:"pincode"`
	Latitude  *float64   `json:"latitude"`
	Longitude *float64   `json:"longitude"`
	IsActive  *bool      `json:"isActive"`
	CreatedAt *time.Time `json:"createdAt"`
	UpdatedAt *time.Time `json:"updatedAt"`
}
