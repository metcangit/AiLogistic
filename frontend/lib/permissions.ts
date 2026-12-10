import type { Role, UserType } from './types'

// Mirrors backend/internal/rbac/permissions.go. The API is the real gatekeeper;
// this only decides which links and buttons to show.
const GRANTS: Record<Role, string[]> = {
  admin: ['*'],
  manager: [
    'users:create', 'users:read', 'users:update',
    'shipments:*', 'orders:*', 'reports:read',
    'locations:read', 'locations:update', 'userbranches:read_own', 'userbranches:update',
    'addresses:read', 'addresses:create', 'addresses:update', 'carriers:*', 'vehicles:*', 'vehicle_types:*', 'capacities:*',
    'statuses:read', 'bookings:*', 'bids:*', 'changes:*', 'history:read', 'bid_priorities:read', 'bid_priorities:manage', 'booking_types:read',
  ],
  dispatcher: [
    'shipments:create', 'shipments:read', 'shipments:update', 'orders:read', 'locations:read', 'userbranches:read_own',
    'addresses:read', 'carriers:read', 'vehicles:read', 'vehicle_types:read', 'capacities:*',
    'statuses:read', 'bookings:*', 'bids:read', 'changes:read', 'history:read', 'bid_priorities:read', 'booking_types:read',
  ],
  driver: ['shipments:read', 'shipments:update_status', 'locations:read', 'userbranches:read_own', 'bookings:read_own', 'capacities:read'],
  customer: ['shipments:read', 'orders:create', 'orders:read', 'locations:read', 'userbranches:read_own', 'bookings:create_own', 'bookings:read_own'],
  vendor: ['bids:create_own', 'bids:read_own', 'bids:respond_own', 'bookings:read_open', 'vehicles:read_own_carrier', 'userbranches:read_own', 'capacities:*'],
}

export function can(role: Role | undefined, permission: string) {
  if (!role) return false
  const grants = GRANTS[role] ?? []
  const [resource] = permission.split(':')
  return grants.some((g) => g === '*' || g === permission || g === `${resource}:*`)
}

export const ROLE_LABEL: Record<Role, string> = {
  admin: 'Admin',
  manager: 'Manager',
  dispatcher: 'Dispatcher',
  driver: 'Driver',
  customer: 'Customer',
  vendor: 'Vendor',
}

export const USER_TYPE_LABEL: Record<UserType, string> = {
  OFFICE_STAFF: 'Office staff',
  FIELD_EXECUTIVE: 'Field executive',
  VENDOR: 'Vendor',
  CUSTOMER: 'Customer',
}

/** Mirrors users.resolveUserType: the type a role gets when none is chosen. */
export function userTypeFor(role: Role): UserType {
  return role === 'driver' ? 'FIELD_EXECUTIVE' : role === 'vendor' ? 'VENDOR' : role === 'customer' ? 'CUSTOMER' : 'OFFICE_STAFF'
}

/** Where each role lands after signing in. */
export function homeFor(role: Role | undefined) {
  if (can(role, 'bookings:read')) return '/bookings'
  if (can(role, 'bids:read_own')) return '/my-bids'
  return '/account'
}

/** Mirrors rbac.CanAssignRole: you can give a role up to your own level. */
const RANK: Role[] = ['customer', 'vendor', 'driver', 'dispatcher', 'manager', 'admin']
export function canAssignRole(actor: Role | undefined, target: Role) {
  return !!actor && RANK.indexOf(actor) >= RANK.indexOf(target)
}
export const ROLES = RANK.slice().reverse()
