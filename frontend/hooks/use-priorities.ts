'use client'

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { del, get, post, put } from '@/lib/api'

export interface BidPriority {
  code: string
  originBranchCode: string
  destinationBranchCode: string
  vehicleTypeCode: string
  carrierCode: string
  priority: number
  isActive: boolean | null
}
export interface AllocationCriteria { code: string; criteriaType: string; name: string | null; description: string | null; sequence: number | null; isActive: boolean | null; removable?: boolean }
export type BroadcastMode = 'ALL_AT_ONCE' | 'TIER_BY_TIER'
export interface BroadcastSettings { mode: BroadcastMode; tierWaitMinutes: number | null }
export type NewPriority = Pick<BidPriority, 'originBranchCode' | 'destinationBranchCode' | 'vehicleTypeCode' | 'carrierCode' | 'priority'>

export const usePriorities = () => useQuery({ queryKey: ['priorities', 'list'], queryFn: () => get<BidPriority[]>('/bid-priorities') })
export const useCriteria = (enabled = true) => useQuery({ enabled, queryKey: ['priorities', 'criteria'], queryFn: () => get<AllocationCriteria[]>('/bid-allocation-criteria') })

export const useBroadcastSettings = () => useQuery({
  queryKey: ['priorities', 'broadcast'],
  queryFn: () => get<BroadcastSettings>('/bid-broadcast-settings'),
})

export function useUpdateBroadcastSettings() {
  const client = useQueryClient()
  return useMutation({
    mutationFn: (input: BroadcastSettings) => put<BroadcastSettings>('/bid-broadcast-settings', input),
    onSuccess: async (saved) => {
      client.setQueryData(['priorities', 'broadcast'], saved)
      await client.invalidateQueries({ queryKey: ['bid-config'] })
    },
  })
}

function usePriorityWrite<V, R>(fn: (v: V) => Promise<R>) {
  const qc = useQueryClient()
  return useMutation({ mutationFn: fn, onSettled: () => qc.invalidateQueries({ queryKey: ['priorities'] }) })
}

export const useAddPriority = () => usePriorityWrite((v: NewPriority) => post<BidPriority>('/bid-priorities', v))
export const useUpdatePriority = () => usePriorityWrite(({ code, ...v }: { code: string; priority?: number; isActive?: boolean }) => put<BidPriority>(`/bid-priorities/${code}`, v))
export const useUpdateCriteria = () => usePriorityWrite(({ code, ...v }: { code: string; isActive?: boolean; sequence?: number }) => put<AllocationCriteria>(`/bid-allocation-criteria/${code}`, v))
export const useAddCriteria = () => usePriorityWrite((criteriaType: string) => post<AllocationCriteria>('/bid-allocation-criteria', { criteriaType }))
export const useRemoveCriteria = () => usePriorityWrite((code: string) => del<void>(`/bid-allocation-criteria/${code}`))
/** Active priorities of one lane (origin branch, destination branch, vehicle type), for the new-request form. */
export const useLanePriorities = (origin: string, destination: string, vehicleType: string, enabled: boolean) =>
  useQuery({
    queryKey: ['priorities', 'lane', origin, destination, vehicleType],
    enabled: enabled && !!origin && !!destination && !!vehicleType,
    queryFn: () => get<BidPriority[]>(`/bid-priorities?${new URLSearchParams({ originBranchCode: origin, destinationBranchCode: destination, vehicleTypeCode: vehicleType })}`),
  })
