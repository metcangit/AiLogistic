package statuses

import (
	"time"

	"logistics/internal/shared/basemodel"
)

const (
	TypeBookingRequest       = "BOOKING_REQUEST"
	TypeBookingBid           = "BOOKING_BID"
	TypeBookingChangeRequest = "BOOKING_CHANGE_REQUEST"
	TypeBookingHistory       = "BOOKING_HISTORY"
)

func validType(statusType string) bool {
	switch statusType {
	case TypeBookingRequest, TypeBookingBid, TypeBookingChangeRequest, TypeBookingHistory:
		return true
	default:
		return false
	}
}

type Status struct {
	basemodel.Base
	ID          string     `json:"-"`
	Name        *string    `json:"name"`
	Description *string    `json:"description"`
	Type        *string    `json:"type"`
	IsActive    *bool      `json:"isActive"`
	CreatedAt   *time.Time `json:"createdAt"`
	UpdatedAt   *time.Time `json:"updatedAt"`
}
