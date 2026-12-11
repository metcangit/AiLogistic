'use client'

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { del, get, post, put } from '@/lib/api'

export interface Capacity {
  code: string
  carrierCode: string | null
  carrierName: string | null
  vehicleTypeCode: string | null
  vehicleTypeName: string | null
  fromDate: string | null
  toDate: string | null
  count: number | null
  isActive: boolean | null
}
/** carrierCode is left out by vendors: the API uses their own carrier. */
export interface CapacityInput { carrierCode?: string; vehicleTypeCode: string; fromDate: string; toDate: string; count: number }

interface CapacityFilters {
  includePast: boolean
  carrierCode: string
  vehicleTypeCode: string
  from: string
  to: string
}

export function useCapacities({ includePast, ...filters }: CapacityFilters, enabled: boolean) {
  const params = new URLSearchParams({ includePast: String(includePast) })
  for (const [key, value] of Object.entries(filters)) {
    if (value) params.set(key, value)
  }
  const query = params.toString()
  return useQuery({
    queryKey: ['capacities', query],
    queryFn: () => get<Capacity[]>(`/vehicle-capacities?${query}`),
    enabled,
  })
}

function useCapacityWrite<V>(fn: (v: V) => Promise<Capacity>) {
  const qc = useQueryClient()
  return useMutation({ mutationFn: fn, onSettled: () => qc.invalidateQueries({ queryKey: ['capacities'] }) })
}

export const useAddCapacity = () => useCapacityWrite((v: CapacityInput) => post<Capacity>('/vehicle-capacities', v))
export const useUpdateCapacity = () => useCapacityWrite(({ code, ...v }: CapacityInput & { code: string }) => put<Capacity>(`/vehicle-capacities/${code}`, v))
export const useRemoveCapacity = () => useCapacityWrite((code: string) => del<Capacity>(`/vehicle-capacities/${code}`))
