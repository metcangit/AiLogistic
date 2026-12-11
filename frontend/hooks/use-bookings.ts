'use client'

import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useRef } from 'react'
import { get, getPage, patch, post, put } from '@/lib/api'
import type { ApprovalMode } from '@/lib/bookings'
import type {
  Bid, BidActionResult, BidConfig, BidResponse, BookingRequest, CreateRequestBody, Customer, FieldExecutive, Vehicle, VehicleType,
} from '@/lib/bookings'

// Lists refresh every 10 s (and on focus), so a vendor's accept shows on the dispatcher board without a reload.
const POLL = 10_000

export const useBidConfig = () => useQuery({ queryKey: ['bid-config'], queryFn: () => get<BidConfig>('/config/bid'), staleTime: Infinity })
export const useVehicleTypes = () => useQuery({ queryKey: ['vehicle-types'], queryFn: () => get<VehicleType[]>('/vehicle-types'), staleTime: 60_000 })
export const useCustomers = () => useQuery({ queryKey: ['customers'], queryFn: () => get<Customer[]>('/customers'), staleTime: 60_000 })

export const useSummary = () =>
  useQuery({ queryKey: ['bookings', 'summary'], queryFn: () => get<Record<string, number>>('/booking-requests/summary'), refetchInterval: POLL, refetchOnWindowFocus: true })

/** Board filters; empty values are left out. bookingType "NONE" means system defaults. */
export interface RequestFilters { origin: string; destination: string; vehicleType: string; bookingType: string; customer: string; from: string; to: string }
export const NO_FILTERS: RequestFilters = { origin: '', destination: '', vehicleType: '', bookingType: '', customer: '', from: '', to: '' }

export function useRequests(f: { tab: string; closed: string; q: string; page: number; pageSize: number; filters?: RequestFilters }) {
  const params = new URLSearchParams({ page: String(f.page), pageSize: String(f.pageSize) })
  if (f.tab === 'CLOSED') {
    if (f.closed) params.set('status', f.closed)
    else params.set('statusGroup', 'CLOSED')
  } else if (f.tab !== 'ALL') params.set('status', f.tab)
  if (f.q) params.set('q', f.q)
  const x = f.filters
  if (x) {
    for (const [key, value] of [['originBranchCode', x.origin], ['destinationBranchCode', x.destination], ['vehicleTypeCode', x.vehicleType],
      ['bookingTypeCode', x.bookingType], ['customer', x.customer.trim()], ['pickupFrom', x.from], ['pickupTo', x.to]] as const) {
      if (value) params.set(key, value)
    }
  }
  return useQuery({
    queryKey: ['bookings', 'list', params.toString()],
    queryFn: () => getPage<BookingRequest[]>(`/booking-requests?${params}`),
    placeholderData: keepPreviousData,
    refetchInterval: POLL,
    refetchOnWindowFocus: true,
  })
}

export const useRequest = (code?: string | null) =>
  useQuery({ queryKey: ['bookings', 'request', code], enabled: !!code, queryFn: () => get<BookingRequest>(`/booking-requests/${code}`), refetchInterval: POLL })

export const useMyBids = () =>
  useQuery({ queryKey: ['bids', 'mine'], queryFn: () => get<Bid[]>('/booking-bids'), refetchInterval: POLL, refetchOnWindowFocus: true })
export const useBid = (code?: string | null) =>
  useQuery({ queryKey: ['bids', 'one', code], enabled: !!code, queryFn: () => get<Bid>(`/booking-bids/${code}`), refetchInterval: POLL })
export const useResponses = (code?: string | null) =>
  useQuery({ queryKey: ['bids', 'responses', code], enabled: !!code, queryFn: () => get<BidResponse[]>(`/booking-bids/${code}/responses`) })
export const useMyVehicles = (vehicleTypeCode?: string | null) =>
  useQuery({ queryKey: ['fleet', 'my-vehicles', vehicleTypeCode], enabled: !!vehicleTypeCode, queryFn: () => get<Vehicle[]>(`/carriers/me/vehicles?vehicleTypeCode=${vehicleTypeCode}`) })
export const useMyFieldExecutives = (enabled: boolean) =>
  useQuery({ queryKey: ['fleet', 'my-field-executives'], enabled, queryFn: () => get<FieldExecutive[]>('/carriers/me/field-executives') })

/** After any write, refresh everything booking-related so the screen shows what the server holds. */
function useWrite<V, R>(fn: (v: V) => Promise<R>) {
  const qc = useQueryClient()
  const pending = useRef(new Map<string, Promise<R>>())
  return useMutation({
    mutationFn: (value: V) => {
      const key = JSON.stringify(value) ?? ''
      const inFlight = pending.current.get(key)
      if (inFlight) return inFlight

      const write = fn(value).finally(() => pending.current.delete(key))
      pending.current.set(key, write)
      return write
    },
    onSettled: () => {
      qc.invalidateQueries({ queryKey: ['bookings'] })
      qc.invalidateQueries({ queryKey: ['bids'] })
      qc.invalidateQueries({ queryKey: ['fleet'] }) // a typed-in vehicle is added to the fleet
    },
  })
}

export const useCreateRequest = () => useWrite((b: CreateRequestBody) => post<BookingRequest>('/booking-requests', b))
export interface RequestTerms { appointmentTime?: string; deliveryTime?: string; baseRate?: string; approvalMode?: ApprovalMode }
export const useUpdateRequest = () =>
  useWrite(({ code, ...v }: RequestTerms & { code: string; version: number }) => patch<BookingRequest>(`/booking-requests/${code}`, v))
export const useRebroadcast = () =>
  useWrite((code: string) => post<{ addedBidCount: number }>(`/booking-requests/${code}/rebroadcast`, {}))
export const useAllocationCarriers = (code: string, enabled: boolean) => useQuery({
  queryKey: ['bookings', 'allocation-carriers', code],
  enabled,
  queryFn: () => get<{ code: string; name: string | null }[]>(`/booking-requests/${code}/allocation-carriers`),
})
export const useAssignCarrier = () =>
  useWrite(({ code, carrierCode }: { code: string; carrierCode: string }) =>
    post<BookingRequest>(`/booking-requests/${code}/assign-carrier`, { carrierCode }))
export const useCancelRequest = () => useWrite((v: { code: string; remarks?: string }) => post<BookingRequest>(`/booking-requests/${v.code}/cancel`, { remarks: v.remarks ?? '' }))
export const useApprove = () => useWrite((v: { code: string; remarks?: string }) => post<BidActionResult>(`/booking-bids/${v.code}/approve`, { remarks: v.remarks ?? '' }))
export const useAccept = () =>
  useWrite((v: { code: string; rate?: string; version?: number | null }) =>
    patch<BidActionResult>(`/booking-bids/${v.code}/status`, { status: 'ACCEPTED', ...(v.rate != null ? { rate: v.rate } : {}), ...(v.version != null ? { version: v.version } : {}) }))
export const useDecline = () =>
  useWrite((v: { code: string; remarks?: string; version?: number | null }) =>
    patch<BidActionResult>(`/booking-bids/${v.code}/status`, { status: 'REJECTED', ...(v.remarks ? { remarks: v.remarks } : {}), ...(v.version != null ? { version: v.version } : {}) }))
export const useUpdateRate = () => useWrite((v: { code: string; rate: string }) => patch<BidActionResult>(`/booking-bids/${v.code}/rate`, { rate: v.rate }))
export const useVehicleDetails = () =>
  useWrite((v: { code: string; vehicleCode?: string; vehicleNumber?: string; driverCode?: string; driverName?: string; driverPhone?: string; helperDriverCode?: string }) =>
    put<BidActionResult>(`/booking-bids/${v.code}/vehicle-details`, {
      ...(v.vehicleCode ? { vehicleCode: v.vehicleCode } : { vehicleNumber: v.vehicleNumber ?? '' }),
      ...(v.driverCode ? { driverCode: v.driverCode } : { driverName: v.driverName ?? '', driverPhone: v.driverPhone ?? '' }),
      ...(v.helperDriverCode ? { helperDriverCode: v.helperDriverCode } : {}),
    }))
export const useRunExpiry = () => useWrite(() => post<{ processed: string[] }>('/internal/jobs/expire', {}))
