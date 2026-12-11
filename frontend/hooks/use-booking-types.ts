'use client'

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { del, get, post, put } from '@/lib/api'
import type { ApprovalMode } from '@/lib/bookings'

/** What a booking config sets on each new request. null means the system default. */
export interface RequestDefaults {
  approvalMode?: ApprovalMode | null
  maxBidResponses?: number | null
  requestExpiryMin?: number | null
  bidExpiryMin?: number | null
  vehicleDetailsRequired?: boolean | null
  vehicleDetailsDueHours?: number | null
}

export interface BookingTypeInput extends RequestDefaults {
  name: string
  allowVendorBidding: boolean
  isActive: boolean
  customSettings?: Record<string, boolean>
}

export interface BookingType extends BookingTypeInput {
  code: string
}

export interface BookingConfigField {
  code: string
  name: string
  settingKey: 'allowVendorBidding' | 'isActive' | null
}

export function useBookingTypes(activeOnly = false, enabled = true) {
  return useQuery({
    queryKey: ['booking-types', activeOnly],
    queryFn: () => get<BookingType[]>(`/booking-types${activeOnly ? '?active=true' : ''}`),
    enabled,
  })
}

export function useSaveBookingType() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: ({ code, name, allowVendorBidding, isActive, customSettings, approvalMode, maxBidResponses, requestExpiryMin,
      bidExpiryMin, vehicleDetailsRequired, vehicleDetailsDueHours }: BookingTypeInput & { code?: string }) => {
      const input = {
        name, allowVendorBidding, isActive, customSettings,
        approvalMode: approvalMode ?? null, maxBidResponses: allowVendorBidding ? maxBidResponses ?? null : null,
        requestExpiryMin: requestExpiryMin ?? null, bidExpiryMin: bidExpiryMin ?? null,
        vehicleDetailsRequired: vehicleDetailsRequired ?? null, vehicleDetailsDueHours: vehicleDetailsDueHours ?? null,
      }
      return code ? put<BookingType>(`/booking-types/${code}`, input) : post<BookingType>('/booking-types', input)
    },
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ['booking-types'] }),
  })
}

export function useBookingConfigFields(enabled: boolean) {
  return useQuery({
    queryKey: ['booking-config-fields'],
    queryFn: () => get<BookingConfigField[]>('/booking-config-fields'),
    enabled,
  })
}

export function useSaveBookingConfigField() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: ({ code, name }: { code?: string; name: string }) => code
      ? put<BookingConfigField>(`/booking-config-fields/${code}`, { name })
      : post<BookingConfigField>('/booking-config-fields', { name }),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ['booking-config-fields'] }),
  })
}

export function useDeleteBookingConfigField() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (code: string) => del<void>(`/booking-config-fields/${code}`),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ['booking-config-fields'] }),
  })
}
