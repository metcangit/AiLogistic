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

	// Booking bid flow: the dispatcher side creates, approves and cancels; a vendor answers its own bids.
	BookingsRead    = "bookings:read"
	BookingsCreate  = "bookings:create"
	BookingsApprove = "bookings:approve"
	BookingsCancel  = "bookings:cancel"
	BookingsRunJobs = "bookings:run_jobs"
	BidsReadOwn     = "bids:read_own"
	BidsRespond     = "bids:respond"
	FleetRead       = "fleet:read"
	FleetManage     = "fleet:manage"
)

var grantsByRole = map[string][]string{
	RoleAdmin:      {"*"},
	RoleManager:    {UsersCreate, UsersRead, UsersUpdate, "shipments:*", "orders:*", "reports:read", LocationsRead, LocationsUpdate, UserBranchesReadOwn, UserBranchesUpdate, "bookings:*", FleetRead},
	RoleDispatcher: {"shipments:create", "shipments:read", "shipments:update", "orders:read", LocationsRead, UserBranchesReadOwn, "bookings:*", FleetRead},
	RoleDriver:     {"shipments:read", "shipments:update_status", LocationsRead, UserBranchesReadOwn},
	RoleCustomer:   {"shipments:read", "orders:create", "orders:read", LocationsRead, UserBranchesReadOwn},
	RoleVendor:     {BidsReadOwn, BidsRespond, UserBranchesReadOwn},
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
