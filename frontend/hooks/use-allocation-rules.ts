'use client'

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { get, post, put } from '@/lib/api'

export type AllocationStrategy = 'MANUAL' | 'FIRST_ACCEPT' | 'LOWEST_RATE'

/** How a request's winning carrier is chosen. The most specific active rule that matches a new request is used. */
export interface AllocationRuleInput {
  name: string
  strategy: AllocationStrategy
  minAcceptedBids?: number | null
  /** Highest rate allowed, as a percentage of the base rate, e.g. "110.00". */
  rateCeilingPercent?: string | null
  requireRemarksOnOverride?: boolean
  fallbackToNextRanked?: boolean
  vehicleTypeCode?: string | null
  originBranchCode?: string | null
  destinationBranchCode?: string | null
  customerCode?: string | null
  priority?: number | null
  isDefault?: boolean
  isActive?: boolean
}
export interface AllocationRule extends AllocationRuleInput { code: string }

export function useAllocationRules(enabled: boolean) {
  return useQuery({ queryKey: ['allocation-rules'], queryFn: () => get<AllocationRule[]>('/bid-allocation-rules'), enabled })
}

export function useSaveAllocationRule() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: ({ code, ...input }: AllocationRuleInput & { code?: string }) => {
      // Empty scopes are left out: the API treats a missing scope as "any".
      const body = Object.fromEntries(Object.entries(input).filter(([, v]) => v !== '' && v !== null && v !== undefined))
      return code ? put<AllocationRule>(`/bid-allocation-rules/${code}`, body) : post<AllocationRule>('/bid-allocation-rules', body)
    },
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ['allocation-rules'] }),
  })
}

export function useDeactivateAllocationRule() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (code: string) => post<AllocationRule>(`/bid-allocation-rules/${code}/deactivate`, {}),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ['allocation-rules'] }),
  })
}
