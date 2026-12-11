// Shapes from the booking API (backend/internal/modules/bookings), camelCase as in the contract.

export type Tone = 'warn' | 'info' | 'violet' | 'good' | 'crit' | 'mute'
export type BidMode = 'ACCEPT_ONLY' | 'ACCEPT_WITH_RATE'
export type ApprovalMode = 'MANUAL' | 'AUTO_FIRST_ACCEPT' | 'AUTO_LOWEST_RATE'

/** Labels and colours for the contract's statuses (the statuses table stores the label as description). */
export const STATUS: Record<string, { label: string; tone: Tone }> = {
  BR_PENDING_ALLOCATION: { label: 'Ready for allocation', tone: 'info' },
  BR_PENDING_BID: { label: 'Pending', tone: 'warn' },
  BR_PENDING_APPROVAL: { label: 'Pending for approval', tone: 'info' },
  BR_VEHICLE_INFO_PENDING: { label: 'Vehicle info pending', tone: 'violet' },
  BR_CONFIRMED: { label: 'Booking confirmed', tone: 'good' },
  BR_REJECTED: { label: 'Rejected', tone: 'crit' },
  BR_EXPIRED: { label: 'Expired', tone: 'mute' },
  BR_CANCELLED: { label: 'Cancelled', tone: 'mute' },
  BB_PENDING: { label: 'Pending', tone: 'warn' },
  BB_ACCEPTED: { label: 'Accepted', tone: 'info' },
  BB_APPROVED: { label: 'Approved', tone: 'violet' },
  BB_CONFIRMED: { label: 'Confirmed', tone: 'good' },
  BB_REJECTED: { label: 'Rejected', tone: 'crit' },
  BB_EXPIRED: { label: 'Expired', tone: 'mute' },
  BB_CANCELLED: { label: 'Cancelled', tone: 'mute' },
}
export interface BidConfig { broadcastMode?: 'ALL_AT_ONCE' | 'TIER_BY_TIER'; bidMode: BidMode; maxBidResponses: number; requestExpiryMin: number; bidExpiryMin: number; approvalModes: ApprovalMode[]; vehicleInfoHours: number }
export interface Customer { code: string; name: string }
export interface VehicleType { code: string; name: string | null; description?: string | null; isActive: boolean | null }

export interface HistoryItem {
  bookingRequestCode: string | null
  bookingBidCode?: string | null
  statusCode: string | null
  text: string | null
  remarks?: string | null
  vendorNames?: string[]
  actor: string | null
  at: string
}

export interface Bid {
  code: string
  bookingRequestCode: string | null
  vendorCode: string | null
  vendorName: string | null
  statusCode: string | null
  /** Money is a decimal string with two places, e.g. "40500.00" (CLAUDE.md). */
  rate: string | null
  rank: number | null
  responseCount: number | null
  isApproved: boolean | null
  approvedBy: string | null
  approvedAt: string | null
  respondedAt: string | null
  expiryInMin: number | null
  expiryDatetime: string | null
  priority: number | null
  vehicleCode: string | null
  vehicleNumber?: string | null
  driverCode: string | null
  driverName?: string | null
  driverPhone?: string | null
  helperDriverCode: string | null
  helperDriverName?: string | null
  version: number | null
  /** Why the offer closed without a booking (bid expiry reasons master). */
  expiryReasonCode?: string | null
  expiryReasonName?: string | null
  request?: BookingRequest
}

export interface BookingRequest {
  code: string
  supportBidding?: boolean | null
  bookingTypeCode?: string | null
  bookingTypeName?: string | null
  bidExpiryInMin?: number | null
  vehicleDetailsRequired?: boolean | null
  vehicleDetailsDueHours?: number | null
  originBranchCode: string | null
  originBranchName: string | null
  destinationBranchCode: string | null
  destinationBranchName: string | null
  customerCode?: string | null
  customerName?: string | null
  specialInstructions?: string | null
  /** Why the request closed without a booking (bid expiry reasons master). */
  expiryReasonCode?: string | null
  expiryReasonName?: string | null
  allocationRuleCode?: string | null
  /** The allocation rule that picks the carrier. */
  allocationRuleName?: string | null
  /** Highest rate the allocation rule accepts, when it sets one (decimal string). */
  maxRate?: string | null
  vehicleTypeCode: string | null
  vehicleTypeName: string | null
  appointmentTime: string | null
  deliveryTime: string | null
  baseRate: string | null
  bidMode: BidMode | null
  maxBidResponses: number | null
  approvalMode: ApprovalMode | null
  expiryInMin: number | null
  expiryDatetime: string | null
  currentPriority: number | null
  vehicleInfoDueAt?: string | null
  statusCode: string | null
  version: number | null
  createdAt: string | null
  bidCount?: number
  acceptedCount?: number
  bestRate?: string
  additionalData?: Record<string, unknown>
  bids?: Bid[]
  history?: HistoryItem[]
}

export interface BidResponse { sequence: number; rate: string | null; rank: number | null; createdAt: string }
export interface Vehicle { code: string; registrationNumber: string | null; vehicleTypeCode: string | null; isActive: boolean | null }
export interface FieldExecutive { code: string; name: string | null; phone: string | null; licenseNumber: string | null; isActive: boolean | null }

export interface BidActionResult {
  bid: Bid
  request: { code: string; statusCode: string }
  autoApproved: boolean
  rejectedBidCodes?: string[]
}

export interface CreateRequestBody {
  supportBidding?: boolean
  bookingTypeCode?: string
  originBranchCode: string
  destinationBranchCode: string
  /** A customer account, or customerName for a customer typed in. */
  customerCode?: string
  customerName?: string
  specialInstructions?: string
  vehicleTypeCode: string
  appointmentTime: string
  deliveryTime: string
  baseRate: string
  approvalMode?: ApprovalMode
  expiryInMin?: number
  bidExpiryInMin?: number
}

export const CLOSED_REQUEST = ['BR_REJECTED', 'BR_EXPIRED', 'BR_CANCELLED']
export const CLOSED_BID = ['BB_REJECTED', 'BB_EXPIRED', 'BB_CANCELLED']
export const isBidding = (s?: string | null) => s === 'BR_PENDING_BID' || s === 'BR_PENDING_APPROVAL'

export const MODE_LABEL: Record<BidMode, string> = { ACCEPT_ONLY: 'Accept only', ACCEPT_WITH_RATE: 'Accept with rate' }
export const APPROVAL_LABEL: Record<ApprovalMode, string> = {
  MANUAL: 'Manual approval',
  AUTO_FIRST_ACCEPT: 'Auto approve first accept',
  AUTO_LOWEST_RATE: 'Auto approve lowest rate',
}

/** ₹1,23,456 from a decimal string such as "123456.00"; paise only when not zero. No float maths. */
export function inr(v?: string | null) {
  if (v == null || v === '') return '-'
  const [whole, paise = ''] = v.split('.')
  const grouped = BigInt(whole || '0').toLocaleString('en-IN')
  return '₹' + grouped + (paise && Number(paise) !== 0 ? '.' + paise.padEnd(2, '0') : '')
}

/** What someone typed ("40500", "40500.5") as the API's rate string ("40500.50"), or null if it isn't a rate above zero. */
export function toRate(input: string): string | null {
  const t = input.trim()
  if (!/^\d{1,10}(\.\d{1,2})?$/.test(t)) return null
  const [whole, paise = ''] = t.split('.')
  const out = BigInt(whole).toString() + '.' + paise.padEnd(2, '0')
  return /^0\.00$/.test(out) ? null : out
}

export const when = (iso?: string | null) =>
  iso ? new Date(iso).toLocaleString('en-IN', { day: '2-digit', month: 'short', hour: '2-digit', minute: '2-digit', hour12: false }) : '-'

export function timeLeft(iso?: string | null) {
  if (!iso) return ''
  const d = new Date(iso).getTime() - Date.now()
  if (d <= 0) return 'deadline passed'
  const h = Math.floor(d / 3600e3)
  const m = Math.floor((d % 3600e3) / 60e3)
  return (h ? `${h}h ` : '') + `${m}m left`
}

/** Value for <input type="datetime-local"> in local time. */
export function localInput(ms: number) {
  const t = new Date(ms)
  t.setMinutes(t.getMinutes() - t.getTimezoneOffset())
  return t.toISOString().slice(0, 16)
}
