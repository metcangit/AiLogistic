// What each list's Excel import expects: the columns, how a row becomes an API request, and where it is sent.
// Names (branches, cities, carriers, vehicle types…) are matched without regard to case; the API checks the rest.

import { post } from './api'
import { APPROVAL_LABEL, toRate, type ApprovalMode, type BookingRequest, type CreateRequestBody } from './bookings'
import { canAssignRole, ROLE_LABEL, ROLES, userTypeFor } from './permissions'
import type { Role } from './types'

export type Row = Record<string, string>
export interface ImportColumn { header: string; required?: boolean; help?: string; example?: string }
export interface ImportSpec<B> {
  /** File name stem of the template, e.g. "vehicles". */
  name: string
  /** Sheet name and panel title, e.g. "Vehicles". */
  sheet: string
  noun: string
  nouns: string
  columns: ImportColumn[]
  /** A short name for the row in messages, e.g. its registration number. */
  label: (row: Row) => string
  /** The request body, or what is wrong with the row. */
  parse: (row: Row) => B | string
  send: (body: B) => Promise<unknown>
}

type Named = { code: string; name?: string | null }

/** Looks a name up in a list (case and extra spaces ignored); the code itself is accepted too. */
function finder(list: Named[] | undefined, what: string) {
  const key = (s: string) => s.trim().toLowerCase().replace(/\s+/g, ' ')
  const map = new Map<string, string>()
  for (const x of list ?? []) {
    map.set(key(x.code), x.code)
    if (x.name) map.set(key(x.name), x.code)
  }
  return (v: string): string | { error: string } => map.get(key(v)) ?? { error: `No ${what} called “${v}”.` }
}
const isErr = (v: unknown): v is { error: string } => typeof v === 'object' && v !== null && 'error' in v

/** Comma-separated names to codes; blank is an empty list. */
function many(find: ReturnType<typeof finder>, v: string): string[] | { error: string } {
  const out: string[] = []
  for (const part of v.split(',').map((s) => s.trim()).filter(Boolean)) {
    const code = find(part)
    if (isErr(code)) return code
    if (!out.includes(code)) out.push(code)
  }
  return out
}

const opt = (v: string) => (v.trim() ? v.trim() : undefined)
function num(v: string, what: string, { min = 0, whole = false } = {}): number | undefined | { error: string } {
  if (!v.trim()) return undefined
  const n = Number(v.replace(/,/g, ''))
  if (!Number.isFinite(n) || n < min || (whole && !Number.isInteger(n))) return { error: `${what} must be ${whole ? 'a whole number' : 'a number'}${min ? ` of at least ${min}` : ''}.` }
  return n
}

/** 2026-12-15, or 15/12/2026 and 15-12-2026 (day first). */
function day(v: string, what: string): string | { error: string } {
  const s = v.trim().split(/[ T]/)[0]
  let m = s.match(/^(\d{4})-(\d{1,2})-(\d{1,2})$/)
  let y: number, mo: number, d: number
  if (m) [y, mo, d] = [Number(m[1]), Number(m[2]), Number(m[3])]
  else if ((m = s.match(/^(\d{1,2})[/.-](\d{1,2})[/.-](\d{4})$/))) [d, mo, y] = [Number(m[1]), Number(m[2]), Number(m[3])]
  else return { error: `${what} must be a date like 2026-12-15 or 15/12/2026.` }
  const t = new Date(y, mo - 1, d)
  if (t.getMonth() !== mo - 1 || t.getDate() !== d) return { error: `${what} is not a real date.` }
  return `${y}-${String(mo).padStart(2, '0')}-${String(d).padStart(2, '0')}`
}

/** A date and time in this computer's time zone, as an ISO timestamp. */
function moment(v: string, what: string): string | { error: string } {
  const date = day(v, what)
  if (isErr(date)) return { error: `${what} must be a date and time like 2026-12-15 10:30 or 15/12/2026 10:30.` }
  const t = v.trim().match(/[ T](\d{1,2}):(\d{2})(?::\d{2})?\s*(am|pm)?$/i)
  if (!t) return { error: `${what} needs a time too, like 2026-12-15 10:30.` }
  let h = Number(t[1])
  if (t[3]) h = (h % 12) + (t[3].toLowerCase() === 'pm' ? 12 : 0)
  const [y, mo, d] = date.split('-').map(Number)
  const at = new Date(y, mo - 1, d, h, Number(t[2]))
  if (h > 23 || Number(t[2]) > 59) return { error: `${what} has a time that does not exist.` }
  return at.toISOString()
}

/** Runs the checks in order and returns the first error, or the values. */
function all<T extends Record<string, unknown>>(v: T): { [K in keyof T]: Exclude<T[K], { error: string }> } | string {
  for (const x of Object.values(v)) if (isErr(x)) return x.error
  return v as never
}

// ---- the lists ----

export const cityImport = (): ImportSpec<{ name: string; state?: string; country?: string }> => ({
  name: 'cities', sheet: 'Cities', noun: 'city', nouns: 'cities',
  columns: [
    { header: 'City', required: true, example: 'Ahmedabad' },
    { header: 'State', example: 'Gujarat' },
    { header: 'Country', help: 'Left blank: India.', example: 'India' },
  ],
  label: (r) => r.City,
  parse: (r) => ({ name: r.City, state: opt(r.State), country: opt(r.Country) ?? 'India' }),
  send: (b) => post('/cities', b),
})

export const branchImport = (cities: Named[] | undefined): ImportSpec<Record<string, string | number | undefined>> => {
  const city = finder(cities, 'city')
  return {
    name: 'branches', sheet: 'Branches', noun: 'branch', nouns: 'branches',
    columns: [
      { header: 'Branch', required: true, example: 'Ahmedabad Hub' },
      { header: 'City', required: true, help: 'A city already on the Cities page.', example: 'Ahmedabad' },
      { header: 'Timezone', help: 'Left blank: Asia/Kolkata.', example: 'Asia/Kolkata' },
      { header: 'Contact', example: 'Ravi Patel' },
      { header: 'Phone', example: '+91 98250 12345' },
      { header: 'Email', example: 'ahmedabad@example.com' },
      { header: 'Latitude', help: 'Decimal degrees, with Longitude. Optional.', example: '23.0225' },
      { header: 'Longitude', help: 'Decimal degrees, with Latitude. Optional.', example: '72.5714' },
    ],
    label: (r) => r.Branch,
    parse: (r) => {
      const v = all({ cityCode: city(r.City), latitude: num(r.Latitude ?? '', 'Latitude', { min: -90 }), longitude: num(r.Longitude ?? '', 'Longitude', { min: -180 }) })
      if (typeof v === 'string') return v
      const lat = v.latitude as number | undefined, lng = v.longitude as number | undefined
      if ((lat === undefined) !== (lng === undefined)) return 'Give both Latitude and Longitude, or neither.'
      if ((lat !== undefined && lat > 90) || (lng !== undefined && lng > 180)) return 'Latitude must be at most 90 and Longitude at most 180.'
      return { name: r.Branch, cityCode: v.cityCode, timezone: opt(r.Timezone) ?? 'Asia/Kolkata', contactName: opt(r.Contact), contactPhone: opt(r.Phone), contactEmail: opt(r.Email),
        ...(lat !== undefined ? { latitude: lat, longitude: lng } : {}) }
    },
    send: (b) => post('/branches', b),
  }
}

export const vehicleTypeImport = (): ImportSpec<{ name: string; description?: string }> => ({
  name: 'vehicle-types', sheet: 'Vehicle types', noun: 'vehicle type', nouns: 'vehicle types',
  columns: [
    { header: 'Vehicle type', required: true, example: 'Truck 24 ft' },
    { header: 'Description', example: 'Closed body, 9 tonnes' },
  ],
  label: (r) => r['Vehicle type'],
  parse: (r) => ({ name: r['Vehicle type'], description: opt(r.Description) }),
  send: (b) => post('/vehicle-types', b),
})

export const carrierImport = (types: Named[] | undefined, branches: Named[] | undefined): ImportSpec<Record<string, unknown>> => {
  const type = finder(types, 'vehicle type')
  const branch = finder(branches, 'branch')
  return {
    name: 'carriers', sheet: 'Carriers', noun: 'carrier', nouns: 'carriers',
    columns: [
      { header: 'Carrier', required: true, example: 'Gujarat Roadways' },
      { header: 'Contact', example: 'Ravi Patel' },
      { header: 'Phone', example: '+91 98250 12345' },
      { header: 'Email', example: 'ops@gujaratroadways.in' },
      { header: 'Backup email' },
      { header: 'Vehicle types', help: 'Names separated by commas. Left blank: offers for every type.', example: 'Truck 20 ft, Tempo 14 ft' },
      { header: 'Branches', help: 'Pickup branches, separated by commas. Left blank: offers from every branch.', example: 'Ahmedabad Hub' },
    ],
    label: (r) => r.Carrier,
    parse: (r) => {
      const v = all({ vehicleTypeCodes: many(type, r['Vehicle types']), branchCodes: many(branch, r.Branches) })
      if (typeof v === 'string') return v
      return { name: r.Carrier, contactName: opt(r.Contact), contactPhone: opt(r.Phone), contactEmail: opt(r.Email), backupEmail: opt(r['Backup email']), ...v }
    },
    send: (b) => post('/carriers', b),
  }
}

export const vehicleImport = (types: Named[] | undefined, carriers: Named[] | undefined): ImportSpec<{ carrierCode: string } & Record<string, unknown>> => {
  const type = finder(types, 'vehicle type')
  const carrier = finder(carriers, 'carrier')
  return {
    name: 'vehicles', sheet: 'Vehicles', noun: 'vehicle', nouns: 'vehicles',
    columns: [
      { header: 'Registration', required: true, example: 'GJ 01 AB 1234' },
      { header: 'Vehicle type', required: true, example: 'Truck 20 ft' },
      { header: 'Carrier', required: true, example: 'Gujarat Roadways' },
      { header: 'Length (m)', example: '6.1' },
      { header: 'Breadth (m)', example: '2.4' },
      { header: 'Capacity (tonnes)', example: '9' },
      { header: 'Trailers', help: 'Trailer numbers separated by commas.' },
    ],
    label: (r) => r.Registration,
    parse: (r) => {
      const v = all({ carrierCode: carrier(r.Carrier), vehicleTypeCode: type(r['Vehicle type']), length: num(r['Length (m)'], 'Length'), breadth: num(r['Breadth (m)'], 'Breadth'), capacity: num(r['Capacity (tonnes)'], 'Capacity') })
      if (typeof v === 'string') return v
      const trailerNumbers = r.Trailers.split(',').map((s) => s.trim()).filter(Boolean)
      return { registrationNumber: r.Registration, ...v, ...(trailerNumbers.length ? { trailerNumbers } : {}) }
    },
    send: ({ carrierCode, ...b }) => post(`/carriers/${carrierCode}/vehicles`, b),
  }
}

export const priorityImport = (branches: Named[] | undefined, types: Named[] | undefined, carriers: Named[] | undefined): ImportSpec<Record<string, unknown>> => {
  const branch = finder(branches, 'branch')
  const type = finder(types, 'vehicle type')
  const carrier = finder(carriers, 'carrier')
  return {
    name: 'carrier-priorities', sheet: 'Carrier priorities', noun: 'priority', nouns: 'priorities',
    columns: [
      { header: 'Origin branch', required: true, example: 'Delhi Hub' },
      { header: 'Destination branch', required: true, example: 'Jaipur Depot' },
      { header: 'Vehicle type', required: true, example: 'Tempo 14 ft' },
      { header: 'Carrier', required: true, example: 'Sagar Roadlines' },
      { header: 'Priority', required: true, help: '1 is asked first; carriers with the same number are asked together.', example: '1' },
    ],
    label: (r) => `${r['Origin branch']} → ${r['Destination branch']}, ${r.Carrier}`,
    parse: (r) => all({
      originBranchCode: branch(r['Origin branch']), destinationBranchCode: branch(r['Destination branch']),
      vehicleTypeCode: type(r['Vehicle type']), carrierCode: carrier(r.Carrier), priority: num(r.Priority, 'Priority', { min: 1, whole: true }),
    }),
    send: (b) => post('/bid-priorities', b),
  }
}

export const capacityImport = (types: Named[] | undefined, carriers: Named[] | undefined, pickCarrier: boolean): ImportSpec<Record<string, unknown>> => {
  const type = finder(types, 'vehicle type')
  const carrier = finder(carriers, 'carrier')
  return {
    name: 'vehicle-capacity', sheet: 'Vehicle capacity', noun: 'capacity entry', nouns: 'capacity entries',
    columns: [
      ...(pickCarrier ? [{ header: 'Carrier', required: true, example: 'Northline Carriers' }] : []),
      { header: 'Vehicle type', required: true, example: 'Truck 20 ft' },
      { header: 'From', required: true, help: 'A future date.', example: '2026-12-20' },
      { header: 'To', required: true, example: '2026-12-31' },
      { header: 'Vehicles', required: true, help: 'How many vehicles of this type you can give.', example: '4' },
    ],
    label: (r) => `${pickCarrier ? `${r.Carrier}, ` : ''}${r['Vehicle type']} ${r.From}`,
    parse: (r) => all({
      ...(pickCarrier ? { carrierCode: carrier(r.Carrier) } : {}),
      vehicleTypeCode: type(r['Vehicle type']), fromDate: day(r.From, 'From'), toDate: day(r.To, 'To'), count: num(r.Vehicles, 'Vehicles', { min: 1, whole: true }),
    }),
    send: (b) => post('/vehicle-capacities', b),
  }
}

type NewUser = { body: Record<string, unknown>; branchCode?: string }
export const userImport = (me: Role | undefined, branches: Named[] | undefined, carriers: Named[] | undefined): ImportSpec<NewUser> => {
  const branch = finder(branches, 'branch')
  const carrier = finder(carriers, 'carrier')
  const roles = ROLES.filter((r) => canAssignRole(me, r))
  const role = finder(roles.map((r) => ({ code: r, name: ROLE_LABEL[r] })), 'role you can give')
  return {
    name: 'users', sheet: 'Users', noun: 'user', nouns: 'users',
    columns: [
      { header: 'Name', required: true, example: 'Ravi Patel' },
      { header: 'Username', required: true, help: 'For signing in.', example: 'ravi.patel' },
      { header: 'Email', required: true, example: 'ravi.patel@example.com' },
      { header: 'Password', required: true, help: 'At least 8 characters. Share it with the person and delete the file afterwards.' },
      { header: 'Role', required: true, help: `One of: ${roles.map((r) => ROLE_LABEL[r]).join(', ')}.`, example: 'Dispatcher' },
      { header: 'Carrier', help: 'For vendors and drivers: the carrier they work for.', example: 'Northline Carriers' },
      { header: 'Home branch', help: 'Added as the default branch.', example: 'Mumbai Hub' },
      { header: 'Phone', help: 'Drivers.', example: '+91 98200 12345' },
      { header: 'Licence number', help: 'Drivers.' },
    ],
    label: (r) => r.Username || r.Name,
    parse: (r) => {
      const v = all({ role: role(r.Role), carrierCode: r.Carrier ? carrier(r.Carrier) : undefined, branchCode: r['Home branch'] ? branch(r['Home branch']) : undefined })
      if (typeof v === 'string') return v
      const rl = v.role as Role
      const body = {
        fullName: r.Name, username: r.Username, email: r.Email, password: r.Password, role: rl, userType: userTypeFor(rl),
        ...(v.carrierCode ? { carrierCode: v.carrierCode } : {}), ...(opt(r.Phone) ? { phone: r.Phone } : {}), ...(opt(r['Licence number']) ? { licenseNumber: r['Licence number'] } : {}),
      }
      return { body, branchCode: v.branchCode }
    },
    send: async ({ body, branchCode }) => {
      const u = await post<{ code: string }>('/users', body)
      if (branchCode) {
        try {
          await post(`/users/${u.code}/branches`, { branchCode, isDefault: true })
        } catch (e) {
          throw new Error(`User added, but the home branch was not: ${e instanceof Error ? e.message : e}`)
        }
      }
    },
  }
}

export const requestImport = (
  branches: Named[] | undefined, types: Named[] | undefined, customers: Named[] | undefined, defaults: { requestExpiryMin: number; bidExpiryMin: number } | undefined,
): ImportSpec<CreateRequestBody> => {
  const branch = finder(branches, 'branch')
  const type = finder(types, 'vehicle type')
  const customer = finder(customers, 'customer')
  const approval = finder(Object.entries(APPROVAL_LABEL).map(([code, name]) => ({ code, name })), 'approval mode')
  return {
    name: 'booking-requests', sheet: 'Booking requests', noun: 'request', nouns: 'requests',
    columns: [
      { header: 'From', required: true, help: 'Origin branch.', example: 'Delhi Hub' },
      { header: 'To', required: true, help: 'Destination branch.', example: 'Jaipur Depot' },
      { header: 'Customer', required: true, help: 'A customer account, or any name for a customer without one.', example: 'Aarav Retail' },
      { header: 'Special instructions', help: 'Shown to the carriers. Optional.', example: 'Call 30 min before pickup' },
      { header: 'Vehicle type', required: true, example: 'Tempo 14 ft' },
      { header: 'Pickup', required: true, help: 'Date and time.', example: '2026-12-15 10:30' },
      { header: 'Delivery', required: true, help: 'After the pickup.', example: '2026-12-15 20:00' },
      { header: 'Base rate (₹)', required: true, example: '14500' },
      { header: 'Approval', help: `${Object.values(APPROVAL_LABEL).join(', ')}. Left blank: Manual approval.` },
      { header: 'Request open for (minutes)', help: `Left blank: ${defaults?.requestExpiryMin ?? 60}.` },
      { header: 'Each offer open for (minutes)', help: `Left blank: ${defaults?.bidExpiryMin ?? 15}.` },
    ],
    label: (r) => `${r.From} → ${r.To}`,
    parse: (r) => {
      const v = all({
        originBranchCode: branch(r.From), destinationBranchCode: branch(r.To), vehicleTypeCode: type(r['Vehicle type']),
        appointmentTime: moment(r.Pickup, 'Pickup'), deliveryTime: moment(r.Delivery, 'Delivery'),
        approvalMode: r.Approval ? approval(r.Approval) : 'MANUAL',
        expiryInMin: num(r['Request open for (minutes)'], 'Request open for', { min: 1, whole: true }),
        bidExpiryInMin: num(r['Each offer open for (minutes)'], 'Each offer open for', { min: 1, whole: true }),
      })
      if (typeof v === 'string') return v
      // A name that matches a customer account uses the account; any other name is kept as typed.
      const account = customer(r.Customer)
      const who = typeof account === 'string' ? { customerCode: account } : { customerName: r.Customer.trim() }
      const instructions = opt(r['Special instructions'] ?? '')
      const baseRate = toRate(r['Base rate (₹)'].replace(/[₹,\s]/g, ''))
      if (!baseRate) return 'Base rate must be an amount above zero, with at most two decimals.'
      if (v.deliveryTime <= v.appointmentTime) return 'Delivery must be after the pickup.'
      return {
        ...v, ...who, ...(instructions ? { specialInstructions: instructions } : {}), baseRate, approvalMode: v.approvalMode as ApprovalMode,
        expiryInMin: v.expiryInMin ?? defaults?.requestExpiryMin ?? 60, bidExpiryInMin: v.bidExpiryInMin ?? defaults?.bidExpiryMin ?? 15,
      }
    },
    send: (b) => post<BookingRequest>('/booking-requests', b),
  }
}
