// Shapes from the booking API (backend/internal/modules/bookings), camelCase as in the contract.

export type Tone = 'warn' | 'info' | 'violet' | 'good' | 'crit' | 'mute'
export type BidMode = 'ACCEPT_ONLY' | 'ACCEPT_WITH_RATE'
export type ApprovalMode = 'MANUAL' | 'AUTO_FIRST_ACCEPT' | 'AUTO_LOWEST_RATE'

/** Labels and colours for the contract's statuses (the statuses table stores the label as description). */
export const STATUS: Record<string, { label: string; tone: Tone }> = {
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
export interface BidConfig { bidMode: BidMode; maxBidResponses: number; requestExpiryMin: number; bidExpiryMin: number; approvalModes: ApprovalMode[]; vehicleInfoHours: number }
export interface Customer { code: string; name: string }
export interface VehicleType { code: string; name: string | null; isActive: boolean | null }

export interface HistoryItem {
  bookingRequestCode: string | null
  bookingBidCode?: string | null
  statusCode: string | null
  text: string | null
  remarks?: string | null
  actor: string | null
  at: string
}

export interface Bid {
  code: string
  bookingRequestCode: string | null
  vendorCode: string | null
  vendorName: string | null
  statusCode: string | null
  rate: number | null
  rank: number | null
  responseCount: number | null
  isApproved: boolean | null
  approvedBy: string | null
  approvedAt: string | null
  respondedAt: string | null
  expiryInMin: number | null
  expiryDatetime: string | null
  priority: number | null
  vehicle: string | null
  vehicleNumber?: string | null
  driver: string | null
  driverName?: string | null
  helperDriver: string | null
  helperDriverName?: string | null
  version: number | null
  request?: BookingRequest
}

export interface BookingRequest {
  code: string
  originBranchCode: string | null
  originBranchName: string | null
  destinationBranchCode: string | null
  destinationBranchName: string | null
  customerCode?: string | null
  customerName?: string | null
  vehicleType: string | null
  vehicleTypeName: string | null
  appointmentTime: string | null
  deliveryTime: string | null
  baseRate: number | null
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
  bestRate?: number
  additionalData?: Record<string, unknown>
  bids?: Bid[]
  history?: HistoryItem[]
}

export interface BidResponse { sequence: number; rate: number | null; rank: number | null; createdAt: string }
export interface Vehicle { code: string; registrationNumber: string | null; vehicleType: string | null; isActive: boolean | null }
export interface FieldExecutive { code: string; name: string | null; phone: string | null; licenseNumber: string | null; isActive: boolean | null }

export interface BidActionResult {
  bid: Bid
  request: { code: string; statusCode: string }
  autoApproved: boolean
  rejectedBidCodes?: string[]
}

export interface CreateRequestBody {
  originBranchCode: string
  destinationBranchCode: string
  customerCode: string
  vehicleType: string
  appointmentTime: string
  deliveryTime: string
  baseRate: number
  approvalMode: ApprovalMode
  expiryInMin: number
  bidExpiryInMin: number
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

export const inr = (n?: number | null) => (n == null ? '-' : '₹' + Number(n).toLocaleString('en-IN', { maximumFractionDigits: 2 }))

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
