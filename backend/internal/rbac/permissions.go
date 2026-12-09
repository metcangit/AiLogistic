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

	LocationsRead   = "locations:read"
	LocationsCreate = "locations:create"
	LocationsUpdate = "locations:update"
	UserBranchesReadOwn = "userbranches:read_own"
)

var grantsByRole = map[string][]string{
	RoleAdmin:      {"*"},
	RoleManager:    {"users:create", "users:read", "users:update", "shipments:*", "orders:*", "reports:read", LocationsRead, LocationsUpdate, UserBranchesReadOwn},
	RoleDispatcher: {"shipments:create", "shipments:read", "shipments:update", "orders:read", LocationsRead, UserBranchesReadOwn},
	RoleDriver:     {"shipments:read", "shipments:update_status", LocationsRead, UserBranchesReadOwn},
	RoleCustomer:   {"shipments:read", "orders:create", "orders:read", LocationsRead, UserBranchesReadOwn},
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
