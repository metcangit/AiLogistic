package rbac

import (
	"slices"
	"strings"
	"unicode"
)

const (
	RoleAdmin      = "admin"
	RoleManager    = "manager"
	RoleDispatcher = "dispatcher"
	RoleDriver     = "driver"
	RoleCustomer   = "customer"
	RoleVendor     = "vendor"

	LocationsRead       = "locations:read"
	LocationsCreate     = "locations:create"
	LocationsUpdate     = "locations:update"
	UserBranchesReadOwn = "userbranches:read_own"
	UserBranchesUpdate  = "userbranches:update"
	UsersCreate         = "users:create"
	UsersRead           = "users:read"
	UsersUpdate         = "users:update"

	AddressesRead   = "addresses:read"
	AddressesCreate = "addresses:create"
	AddressesUpdate = "addresses:update"
	CarriersAll     = "carriers:*"
	VehiclesAll     = "vehicles:*"
	VehicleTypesAll = "vehicle_types:*"
	CapacitiesAll   = "capacities:*"
	StatusesRead    = "statuses:read"
	StatusesCreate  = "statuses:create"
	StatusesUpdate  = "statuses:update"
	BookingsAll     = "bookings:*"
	BidsAll         = "bids:*"
	ChangesAll      = "changes:*"
	HistoryRead     = "history:read"

	// Fleet: carriers, their vehicles and drivers, and vehicle types.
	CarriersRead       = "carriers:read"
	CarriersCreate     = "carriers:create"
	CarriersUpdate     = "carriers:update"
	VehiclesCreate     = "vehicles:create"
	VehiclesUpdate     = "vehicles:update"
	VehicleTypesCreate = "vehicle_types:create"
	VehicleTypesUpdate = "vehicle_types:update"

	// Vehicle capacity: every role can read it; vendors and office staff maintain it.
	// Vendors and field executives only reach their own carrier's rows (enforced in the service).
	CapacitiesRead   = "capacities:read"
	CapacitiesCreate = "capacities:create"
	CapacitiesUpdate = "capacities:update"
	CapacitiesDelete = "capacities:delete"

	// Bid priorities: which carriers are asked first for a lane, and the allocation criteria configuration.
	BidPrioritiesRead   = "bid_priorities:read"
	BidPrioritiesManage = "bid_priorities:manage"

	// Booking bid flow: staff create, approve and cancel requests; a vendor answers its own carrier's bids.
	BookingsRead             = "bookings:read"
	BookingsCreate           = "bookings:create"
	BookingsApprove          = "bookings:approve"
	BookingsCancel           = "bookings:cancel"
	BookingsRebroadcast      = "bookings:rebroadcast"
	BookingsUpdate           = "bookings:update"
	BookingsRunJobs          = "bookings:run_jobs"
	BookingTypesRead         = "booking_types:read"
	BookingTypesManage       = "booking_types:manage"
	BidAllocationRulesManage = "bid_allocation_rules:manage"

	BookingsReadOwn        = "bookings:read_own"
	BookingsCreateOwn      = "bookings:create_own"
	BookingsReadOpen       = "bookings:read_open"
	BidsCreateOwn          = "bids:create_own"
	BidsReadOwn            = "bids:read_own"
	BidsRespondOwn         = "bids:respond_own"
	VehiclesReadOwnCarrier = "vehicles:read_own_carrier"
)

var grantsByRole = map[string][]string{
	RoleAdmin: {"*"},
	RoleManager: {UsersCreate, UsersRead, UsersUpdate, "shipments:*", "orders:*", "reports:read", LocationsRead, LocationsUpdate, UserBranchesReadOwn, UserBranchesUpdate,
		AddressesRead, AddressesCreate, AddressesUpdate, CarriersAll, VehiclesAll, VehicleTypesAll, CapacitiesAll,
		StatusesRead, BookingsAll, BidsAll, ChangesAll, HistoryRead, BidPrioritiesRead, BidPrioritiesManage, BookingTypesRead},
	RoleDispatcher: {"shipments:create", "shipments:read", "shipments:update", "orders:read", LocationsRead, UserBranchesReadOwn,
		AddressesRead, CarriersRead, "vehicles:read", "vehicle_types:read", CapacitiesAll,
		StatusesRead, BookingsAll, "bids:read", "changes:read", HistoryRead, BidPrioritiesRead, BookingTypesRead},
	RoleDriver:   {"shipments:read", "shipments:update_status", LocationsRead, UserBranchesReadOwn, BookingsReadOwn, CapacitiesRead},
	RoleCustomer: {"shipments:read", "orders:create", "orders:read", LocationsRead, UserBranchesReadOwn, BookingsCreateOwn, BookingsReadOwn},
	RoleVendor:   {BidsCreateOwn, BidsReadOwn, BidsRespondOwn, BookingsReadOpen, VehiclesReadOwnCarrier, UserBranchesReadOwn, CapacitiesAll},
}

// CanAssignRole compares roles from lowest to highest privilege.
func CanAssignRole(actorRole, targetRole string) bool {
	ranks := [...]string{RoleCustomer, RoleVendor, RoleDriver, RoleDispatcher, RoleManager, RoleAdmin}
	actor, target := slices.Index(ranks[:], actorRole), slices.Index(ranks[:], targetRole)
	return target >= 0 && actor >= target
}

func IsValidRole(role string) bool {
	_, ok := grantsByRole[role]
	return ok
}

func Can(role, perm string) bool {
	grants := grantsByRole[role]
	if perm == "*" {
		return slices.Contains(grants, "*")
	}

	resource, action, ok := strings.Cut(perm, ":")
	if !ok || resource == "" || action == "" || strings.Contains(resource, "*") ||
		strings.Contains(action, ":") || strings.ContainsFunc(perm, unicode.IsSpace) ||
		(action != "*" && strings.Contains(action, "*")) {
		return false
	}
	return slices.Contains(grants, perm) ||
		slices.Contains(grants, resource+":*") ||
		slices.Contains(grants, "*")
}
