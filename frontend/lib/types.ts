// Shapes returned by the Go API (backend/internal/modules/*/model.go).

export type Role = 'admin' | 'manager' | 'dispatcher' | 'driver' | 'customer' | 'vendor'

export type UserType = 'OFFICE_STAFF' | 'FIELD_EXECUTIVE' | 'VENDOR' | 'CUSTOMER'

/** The signed-in user, as /auth/login, /auth/refresh and /auth/me return it. */
export interface User {
  code: string
  username: string
  email: string
  fullName: string
  role: Role
  userType?: UserType | null
  branchCode?: string | null
  carrierCode?: string | null
}

/** A branch the signed-in user is assigned to. */
export interface BranchProfile {
  code: string
  name?: string | null
  cityCode?: string | null
  timezone?: string | null
  isDefault: boolean
}

export interface BranchContext {
  branches: BranchProfile[]
  defaultBranchCode?: string | null
}

/** Login also returns the branch context; refresh doesn't. */
export interface Session extends Partial<BranchContext> {
  access_token: string
  expires_in: number
  user: User
}

export interface Me extends BranchContext {
  user: User
}

interface Audit {
  code: string
  createdBy?: string | null
  updatedBy?: string | null
  createdAt?: string
  updatedAt?: string
}

export interface City extends Audit {
  name?: string | null
  state?: string | null
  country?: string | null
  is_active?: boolean | null
}

export interface Branch extends Audit {
  name?: string | null
  city_code?: string | null
  timezone: string
  contact_name?: string | null
  contact_phone?: string | null
  contact_email?: string | null
  is_active?: boolean | null
}

// For PATCH: a missing key means "leave as is", null clears the value.
export type CityInput = Partial<{
  name: string | null
  state: string | null
  country: string | null
  is_active: boolean | null
}>

export type BranchInput = Partial<{
  name: string | null
  city_code: string | null
  timezone: string | null
  contact_name: string | null
  contact_phone: string | null
  contact_email: string | null
  is_active: boolean | null
}>

// ---- users module (snake_case fields, camelCase audit fields) ----

export interface ManagedUser extends Audit {
  username: string
  email: string
  full_name: string
  role: Role
  is_active: boolean
  userType?: UserType | null
  /** Home branch: the default of the user's branches. */
  branchCode?: string | null
  /** The carrier a vendor answers bids for, or a field executive drives for. */
  carrierCode?: string | null
  phone?: string | null
  licenseNumber?: string | null
}

export interface UserPage {
  users: ManagedUser[]
  total: number
  limit: number
  offset: number
}

/** Fields can be left out but never null. */
export type CreateUserInput = { username: string; email: string; password: string; full_name: string; role: Role; userType?: UserType; carrierCode?: string | null; phone?: string; licenseNumber?: string }
export type UpdateUserInput = Partial<CreateUserInput & { is_active: boolean }>

/** GET /users/{code}/branches */
export interface AssignedBranch {
  branchCode: string
  name?: string | null
  cityCode?: string | null
  city?: string | null
  timezone?: string | null
  isDefault: boolean
}
