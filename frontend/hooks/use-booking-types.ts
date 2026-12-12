'use client'

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { del, get, post, put } from '@/lib/api'

/** What a booking type sets on each new request. null means the system default. */
export interface RequestDefaults {
  maxBidResponses?: number | null
}

export interface BookingTypeInput extends RequestDefaults {
  name: string
  supportBidding?: boolean
  allowVendorBidding: boolean
  isActive: boolean
  customSettings?: Record<string, boolean>
}

export interface BookingType extends BookingTypeInput {
  code: string
}

export function supportsBidding(config: Pick<BookingTypeInput, 'supportBidding' | 'allowVendorBidding'>) {
  return config.supportBidding !== false && config.allowVendorBidding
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
    mutationFn: ({ code, name, supportBidding, allowVendorBidding, isActive, customSettings, maxBidResponses }: BookingTypeInput & { code?: string }) => {
      const input = { name, supportBidding, allowVendorBidding, isActive, customSettings, maxBidResponses: allowVendorBidding ? maxBidResponses ?? null : null }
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

/** Why a request or offer closed without a booking. Codes are fixed; the name, description and on/off can change. */
export interface ExpiryReason { code: string; name: string; description: string | null; isActive: boolean }

export function useExpiryReasons(enabled: boolean) {
  return useQuery({
    queryKey: ['bid-expiry-reasons'],
    queryFn: () => get<ExpiryReason[]>('/bid-expiry-reasons'),
    enabled,
  })
}

export function useSaveExpiryReason() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: ({ code, name, description, isActive }: ExpiryReason) =>
      put<ExpiryReason>(`/bid-expiry-reasons/${code}`, { name, description: description ?? '', isActive }),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['bid-expiry-reasons'] })
      queryClient.invalidateQueries({ queryKey: ['bookings'] })
    },
  })
}
