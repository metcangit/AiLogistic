import type { Role } from './types'

// Mirrors backend/internal/rbac/permissions.go. The API is the real gatekeeper;
// this only decides which links and buttons to show.
const GRANTS: Record<Role, string[]> = {
  admin: ['*'],
  manager: [
    'users:create', 'users:read', 'users:update',
    'shipments:*', 'orders:*', 'reports:read',
    'locations:read', 'locations:update', 'userbranches:read_own', 'userbranches:update',
    'addresses:read', 'addresses:create', 'addresses:update', 'carriers:*', 'vehicles:*', 'vehicle_types:*', 'capacities:*',
    'statuses:read', 'bookings:*', 'bids:*', 'changes:*', 'history:read',
  ],
  dispatcher: [
    'shipments:create', 'shipments:read', 'shipments:update', 'orders:read', 'locations:read', 'userbranches:read_own',
    'addresses:read', 'carriers:read', 'vehicles:read', 'vehicle_types:read', 'capacities:read',
    'statuses:read', 'bookings:*', 'bids:read', 'changes:read', 'history:read',
  ],
  driver: ['shipments:read', 'shipments:update_status', 'locations:read', 'userbranches:read_own', 'bookings:read_own'],
  customer: ['shipments:read', 'orders:create', 'orders:read', 'locations:read', 'userbranches:read_own', 'bookings:create_own', 'bookings:read_own'],
  vendor: ['bids:create_own', 'bids:read_own', 'bids:respond_own', 'bookings:read_open', 'vehicles:read_own_carrier', 'userbranches:read_own'],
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
