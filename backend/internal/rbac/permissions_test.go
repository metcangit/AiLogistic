package rbac

import "testing"

func TestCan(t *testing.T) {
	tests := []struct {
		name string
		role string
		perm string
		want bool
	}{
		{name: "manager can create users", role: RoleManager, perm: "users:create", want: true},
		{name: "manager can update users", role: RoleManager, perm: "users:update", want: true},
		{name: "manager can read reports", role: RoleManager, perm: "reports:read", want: true},
		{name: "shipment wildcard matches an action", role: RoleManager, perm: "shipments:cancel", want: true},
		{name: "order wildcard matches an action", role: RoleManager, perm: "orders:delete", want: true},
		{name: "manager has full shipment access", role: RoleManager, perm: "shipments:*", want: true},
		{name: "admin can act on any resource", role: RoleAdmin, perm: "settings:rotate", want: true},
		{name: "admin has global access", role: RoleAdmin, perm: "*", want: true},
		{name: "dispatcher can update shipments", role: RoleDispatcher, perm: "shipments:update", want: true},
		{name: "driver can update shipment status", role: RoleDriver, perm: "shipments:update_status", want: true},
		{name: "customer can create orders", role: RoleCustomer, perm: "orders:create", want: true},
		{name: "manager cannot delete users", role: RoleManager, perm: "users:delete"},
		{name: "resource prefix is not a wildcard match", role: RoleManager, perm: "shipments_archive:read"},
		{name: "manager does not have global access", role: RoleManager, perm: "*"},
		{name: "dispatcher does not have full shipment access", role: RoleDispatcher, perm: "shipments:*"},
		{name: "dispatcher cannot delete shipments", role: RoleDispatcher, perm: "shipments:delete"},
		{name: "driver cannot perform general shipment updates", role: RoleDriver, perm: "shipments:update"},
		{name: "customer cannot read users", role: RoleCustomer, perm: "users:read"},
		{name: "vendor creates own bids", role: RoleVendor, perm: BidsCreateOwn, want: true},
		{name: "vendor responds to own bids", role: RoleVendor, perm: BidsRespondOwn, want: true},
		{name: "vendor reads own bids", role: RoleVendor, perm: BidsReadOwn, want: true},
		{name: "vendor reads open bookings", role: RoleVendor, perm: BookingsReadOpen, want: true},
		{name: "vendor reads own carrier vehicles", role: RoleVendor, perm: VehiclesReadOwnCarrier, want: true},
		{name: "vendor cannot read all vehicles", role: RoleVendor, perm: "vehicles:read"},
		{name: "vendor maintains capacity", role: RoleVendor, perm: CapacitiesCreate, want: true},
		{name: "dispatcher maintains capacity", role: RoleDispatcher, perm: CapacitiesUpdate, want: true},
		{name: "driver reads capacity", role: RoleDriver, perm: CapacitiesRead, want: true},
		{name: "driver cannot add capacity", role: RoleDriver, perm: CapacitiesCreate},
		{name: "customer cannot remove capacity", role: RoleCustomer, perm: CapacitiesDelete},
		{name: "customer cannot read carriers' capacity", role: RoleCustomer, perm: CapacitiesRead},
		{name: "manager vehicle wildcard matches update", role: RoleManager, perm: "vehicles:update", want: true},
		{name: "manager cannot create statuses", role: RoleManager, perm: StatusesCreate},
		{name: "manager cannot update statuses", role: RoleManager, perm: StatusesUpdate},
		{name: "dispatcher can update bookings", role: RoleDispatcher, perm: "bookings:update", want: true},
		{name: "dispatcher cannot create addresses", role: RoleDispatcher, perm: AddressesCreate},
		{name: "customer can create own bookings", role: RoleCustomer, perm: BookingsCreateOwn, want: true},
		{name: "driver can read own bookings", role: RoleDriver, perm: BookingsReadOwn, want: true},
		{name: "driver cannot read all bookings", role: RoleDriver, perm: "bookings:read"},
		{name: "unknown role", role: "guest", perm: "orders:read"},
		{name: "empty permission", role: RoleAdmin},
		{name: "missing resource", role: RoleAdmin, perm: ":read"},
		{name: "missing action", role: RoleAdmin, perm: "users:"},
		{name: "multiple separators", role: RoleAdmin, perm: "users:read:extra"},
		{name: "partial wildcard", role: RoleAdmin, perm: "users:rea*"},
		{name: "permission with whitespace", role: RoleAdmin, perm: "users: read"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Can(tt.role, tt.perm); got != tt.want {
				t.Errorf("Can(%q, %q) = %t, want %t", tt.role, tt.perm, got, tt.want)
			}
		})
	}
}
