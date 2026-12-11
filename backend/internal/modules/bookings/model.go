package bookings

import (
	"encoding/json"
	"logistics/internal/shared/money"
	"time"

	"logistics/internal/shared/basemodel"
)

// Status names from the API contract. Each is a row of the statuses table (name = key, description = label).
const (
	BRPendingAllocation  = "BR_PENDING_ALLOCATION"
	BRPendingBID         = "BR_PENDING_BID"
	BRPendingApproval    = "BR_PENDING_APPROVAL"
	BRVehicleInfoPending = "BR_VEHICLE_INFO_PENDING"
	BRConfirmed          = "BR_CONFIRMED"
	BRRejected           = "BR_REJECTED"
	BRExpired            = "BR_EXPIRED"
	BRCancelled          = "BR_CANCELLED"

	BBPending   = "BB_PENDING"
	BBAccepted  = "BB_ACCEPTED"
	BBApproved  = "BB_APPROVED"
	BBConfirmed = "BB_CONFIRMED"
	BBRejected  = "BB_REJECTED"
	BBExpired   = "BB_EXPIRED"
	BBCancelled = "BB_CANCELLED"

	ModeAcceptOnly     = "ACCEPT_ONLY"
	ModeAcceptWithRate = "ACCEPT_WITH_RATE"

	ApprovalManual          = "MANUAL"
	ApprovalAutoFirstAccept = "AUTO_FIRST_ACCEPT"
	ApprovalAutoLowestRate  = "AUTO_LOWEST_RATE"
)

var approvalModes = []string{ApprovalManual, ApprovalAutoFirstAccept, ApprovalAutoLowestRate}

// Config mirrors config.BidConfig so this package does not import the config package.
type Config struct {
	BidMode          string `json:"bidMode"`
	MaxBidResponses  int    `json:"maxBidResponses"`
	RequestExpiryMin int    `json:"requestExpiryMin"` // default minutes a request stays open
	BroadcastMode    string `json:"broadcastMode"`
	BidExpiryMin     int    `json:"bidExpiryMin"` // default minutes one bid stays open
	// DefaultBidWindowHours is RequestExpiryMin in hours, rounded up. Kept so the current frontend keeps working.
	DefaultBidWindowHours int      `json:"defaultBidWindowHours"`
	ApprovalModes         []string `json:"approvalModes"`
	VehicleInfoHours      int      `json:"vehicleInfoHours"`
}

// request is a booking_requests row.
type request struct {
	basemodel.Model
	SupportBidding         *bool
	BidBroadcastMode       *string
	AllocationRuleCode     *string
	BookingTypeCode        *string
	BookingTypeName        *string
	BidExpiryInMin         *int
	VehicleDetailsRequired *bool
	VehicleDetailsDueHours *int
	OriginBranchCode       *string
	DestinationBranchCode  *string
	CustomerCode           *string
	CustomerName           *string // typed in when the customer has no account
	SpecialInstructions    *string
	VehicleTypeCode        *string
	AppointmentTime        *time.Time
	DeliveryTime           *time.Time
	BaseRate               *money.Rate
	BidMode                *string
	MaxBidResponses        *int
	ApprovalMode           *string
	ExpiryInMin            *int
	ExpiryDatetime         *time.Time
	CurrentPriority        *int
	VehicleInfoDueAt       *time.Time
	StatusCode             *string
	Version                *int
	AdditionalData         json.RawMessage
}

// bid is a booking_bids row.
type bid struct {
	basemodel.Model
	BookingRequestCode *string
	VendorCode         *string
	StatusCode         *string
	VehicleCode        *string
	DriverCode         *string
	HelperDriverCode   *string
	Rate               *money.Rate
	Rank               *int
	ResponseCount      *int
	IsApproved         *bool
	ApprovedBy         *string
	ApprovedAt         *time.Time
	RespondedAt        *time.Time
	ExpiryInMin        *int
	ExpiryDatetime     *time.Time
	Priority           *int
	Version            *int
}

// ---- API shapes (camelCase, as in the contract) ----

type BookingRequest struct {
	SupportBidding         *bool           `json:"supportBidding"`
	BidBroadcastMode       *string         `json:"bidBroadcastMode"`
	AllocationRuleCode     *string         `json:"allocationRuleCode"`
	AllocationRuleName     *string         `json:"allocationRuleName,omitempty"` // the rule that picks the carrier
	MaxRate                *money.Rate     `json:"maxRate,omitempty"`            // highest rate the rule accepts (its ceiling), rounded down to the paisa
	Code                   string          `json:"code"`
	BookingTypeCode        *string         `json:"bookingTypeCode"`
	BookingTypeName        *string         `json:"bookingTypeName"`
	BidExpiryInMin         *int            `json:"bidExpiryInMin"`
	VehicleDetailsRequired *bool           `json:"vehicleDetailsRequired"`
	VehicleDetailsDueHours *int            `json:"vehicleDetailsDueHours"`
	OriginBranchCode       *string         `json:"originBranchCode"`
	OriginBranchName       *string         `json:"originBranchName"`
	DestinationBranchCode  *string         `json:"destinationBranchCode"`
	DestinationBranchName  *string         `json:"destinationBranchName"`
	CustomerCode           *string         `json:"customerCode"`
	CustomerName           *string         `json:"customerName"`
	SpecialInstructions    *string         `json:"specialInstructions"`
	ExpiryReasonCode       *string         `json:"expiryReasonCode,omitempty"` // why it closed without a booking
	ExpiryReasonName       *string         `json:"expiryReasonName,omitempty"`
	VehicleTypeCode        *string         `json:"vehicleTypeCode"`
	VehicleTypeName        *string         `json:"vehicleTypeName"`
	AppointmentTime        *time.Time      `json:"appointmentTime"`
	DeliveryTime           *time.Time      `json:"deliveryTime"`
	BaseRate               *money.Rate     `json:"baseRate"`
	BidMode                *string         `json:"bidMode"`
	MaxBidResponses        *int            `json:"maxBidResponses"`
	ApprovalMode           *string         `json:"approvalMode"`
	ExpiryInMin            *int            `json:"expiryInMin"`
	ExpiryDatetime         *time.Time      `json:"expiryDatetime"`
	BidExpiresAt           *time.Time      `json:"bidExpiresAt"` // same value as expiryDatetime, kept for the current frontend
	CurrentPriority        *int            `json:"currentPriority"`
	VehicleInfoDueAt       *time.Time      `json:"vehicleInfoDueAt,omitempty"`
	StatusCode             *string         `json:"statusCode"`
	Version                *int            `json:"version"`
	CreatedBy              *string         `json:"createdBy"`
	CreatedAt              *time.Time      `json:"createdAt"`
	BidCount               *int            `json:"bidCount,omitempty"`
	AcceptedCount          *int            `json:"acceptedCount,omitempty"`
	BestRate               *money.Rate     `json:"bestRate,omitempty"`
	AdditionalData         json.RawMessage `json:"additionalData,omitempty"`
	Bids                   []Bid           `json:"bids,omitempty"`
	History                []HistoryItem   `json:"history,omitempty"`
}

type Bid struct {
	Code               string          `json:"code"`
	BookingRequestCode *string         `json:"bookingRequestCode"`
	VendorCode         *string         `json:"vendorCode"`
	VendorName         *string         `json:"vendorName"`
	StatusCode         *string         `json:"statusCode"`
	Rate               *money.Rate     `json:"rate"`
	Rank               *int            `json:"rank"`
	ResponseCount      *int            `json:"responseCount"`
	IsApproved         *bool           `json:"isApproved"`
	ApprovedBy         *string         `json:"approvedBy"`
	ApprovedAt         *time.Time      `json:"approvedAt"`
	RespondedAt        *time.Time      `json:"respondedAt"`
	ExpiryInMin        *int            `json:"expiryInMin"`
	ExpiryDatetime     *time.Time      `json:"expiryDatetime"`
	Priority           *int            `json:"priority"`
	VehicleCode        *string         `json:"vehicleCode"`
	VehicleNumber      *string         `json:"vehicleNumber,omitempty"`
	DriverCode         *string         `json:"driverCode"`
	DriverName         *string         `json:"driverName,omitempty"`
	DriverPhone        *string         `json:"driverPhone,omitempty"`
	HelperDriverCode   *string         `json:"helperDriverCode"`
	HelperDriverName   *string         `json:"helperDriverName,omitempty"`
	Version            *int            `json:"version"`
	ExpiryReasonCode   *string         `json:"expiryReasonCode,omitempty"` // why the offer closed without a booking
	ExpiryReasonName   *string         `json:"expiryReasonName,omitempty"`
	Request            *BookingRequest `json:"request,omitempty"`
}

type BidResponse struct {
	Sequence  int         `json:"sequence"`
	Rate      *money.Rate `json:"rate"`
	Rank      *int        `json:"rank"`
	CreatedAt time.Time   `json:"createdAt"`
}

type HistoryItem struct {
	BookingRequestCode *string   `json:"bookingRequestCode"`
	BookingBidCode     *string   `json:"bookingBidCode,omitempty"`
	StatusCode         *string   `json:"statusCode"`
	Text               *string   `json:"text"`
	Remarks            *string   `json:"remarks,omitempty"`
	VendorNames        []string  `json:"vendorNames,omitempty"`
	Actor              *string   `json:"actor"`
	At                 time.Time `json:"at"`
}

type Customer struct {
	Code string `json:"code"`
	Name string `json:"name"`
}

type RebroadcastResult struct {
	AddedBidCount int `json:"addedBidCount"`
}

// BidActionResult is what the vendor and approve calls return.
type BidActionResult struct {
	Bid              Bid              `json:"bid"`
	Request          RequestStatusRef `json:"request"`
	AutoApproved     bool             `json:"autoApproved"`
	RejectedBidCodes []string         `json:"rejectedBidCodes,omitempty"`
}

type RequestStatusRef struct {
	Code       string `json:"code"`
	StatusCode string `json:"statusCode"`
}

type Page struct {
	Page     int `json:"page"`
	PageSize int `json:"pageSize"`
	Total    int `json:"total"`
}

type ListFilter struct {
	Status                string
	StatusGroup           string
	VehicleTypeCode       string
	OriginBranchCode      string
	DestinationBranchCode string
	BookingTypeCode       string // "NONE" for requests made with system defaults
	Customer              string // part of the customer's name
	PickupFrom, PickupTo  string // YYYY-MM-DD, India time, both inclusive
	Q                     string
	Page                  int
	PageSize              int
}

// ---- inputs ----

type CreateRequestInput struct {
	SupportBidding        *bool           `json:"supportBidding"`
	BookingTypeCode       string          `json:"bookingTypeCode"`
	OriginBranchCode      string          `json:"originBranchCode"`
	DestinationBranchCode string          `json:"destinationBranchCode"`
	CustomerCode          string          `json:"customerCode"`
	CustomerName          string          `json:"customerName"` // instead of customerCode: a customer without an account
	SpecialInstructions   string          `json:"specialInstructions"`
	VehicleTypeCode       string          `json:"vehicleTypeCode"`
	AppointmentTime       time.Time       `json:"appointmentTime"`
	DeliveryTime          time.Time       `json:"deliveryTime"`
	BaseRate              *money.Rate     `json:"baseRate"`
	ApprovalMode          string          `json:"approvalMode"`
	ExpiryInMin           int             `json:"expiryInMin"`    // minutes the request stays open (default 60)
	BidExpiryInMin        int             `json:"bidExpiryInMin"` // minutes each bid stays open (default 15)
	BidWindowHours        int             `json:"bidWindowHours"` // legacy: hours the request stays open; expiryInMin wins
	AdditionalData        json.RawMessage `json:"additionalData"`
}

// UpdateRequestInput changes a request that no carrier has accepted yet. Fields left out stay as they are;
// version is the one the editor read, so a change made meanwhile is not overwritten.
type UpdateRequestInput struct {
	AppointmentTime *time.Time  `json:"appointmentTime"`
	DeliveryTime    *time.Time  `json:"deliveryTime"`
	BaseRate        *money.Rate `json:"baseRate"`
	ApprovalMode    *string     `json:"approvalMode"`
	Version         *int        `json:"version"`
}

type RemarksInput struct {
	Remarks string `json:"remarks"`
}

type StatusInput struct {
	Status  string      `json:"status"` // ACCEPTED, or REJECTED to decline
	Rate    *money.Rate `json:"rate"`
	Version *int        `json:"version"`
	Remarks string      `json:"remarks"` // optional reason when declining
}

type RateInput struct {
	Rate    *money.Rate `json:"rate"`
	Version *int        `json:"version"`
}

// VehicleDetailsInput names a fleet vehicle (vehicleCode) or a typed-in registration (vehicleNumber), and a fleet
// driver (driverCode) or a typed-in driver (driverName and driverPhone).
type VehicleDetailsInput struct {
	VehicleCode      string  `json:"vehicleCode"`
	VehicleNumber    string  `json:"vehicleNumber"`
	DriverCode       string  `json:"driverCode"`
	DriverName       string  `json:"driverName"`
	DriverPhone      string  `json:"driverPhone"`
	HelperDriverCode *string `json:"helperDriverCode"`
}
