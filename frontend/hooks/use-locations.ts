'use client'

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { get, patch, post } from '@/lib/api'
import type { Branch, BranchInput, City, CityInput } from '@/lib/types'

export const keys = {
  cities: ['cities'] as const,
  city: (code: string) => ['cities', code] as const,
  branches: ['branches'] as const,
  branch: (code: string) => ['branches', code] as const,
}

export const useCities = () => useQuery({ queryKey: keys.cities, queryFn: () => get<City[]>('/cities') })
export const useCity = (code: string) => useQuery({ queryKey: keys.city(code), queryFn: () => get<City>(`/cities/${code}`) })
export const useBranches = () => useQuery({ queryKey: keys.branches, queryFn: () => get<Branch[]>('/branches') })
export const useBranch = (code: string) =>
  useQuery({ queryKey: keys.branch(code), queryFn: () => get<Branch>(`/branches/${code}`) })

export function useCreateCity() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (input: CityInput) => post<City>('/cities', input),
    onSuccess: (city) => {
      qc.setQueryData(keys.city(city.code), city)
      // Add it to the cached list now, so the next screen can use it before the refetch lands.
      qc.setQueryData<City[]>(keys.cities, (old) => (old ? [...old.filter((c) => c.code !== city.code), city] : old))
      qc.invalidateQueries({ queryKey: keys.cities, exact: true })
    },
  })
}

export function useUpdateCity(code: string) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (input: CityInput) => patch<City>(`/cities/${code}`, input),
    onSuccess: (city) => {
      qc.setQueryData(keys.city(code), city)
      qc.setQueryData<City[]>(keys.cities, (old) => old?.map((c) => (c.code === code ? city : c)))
      qc.invalidateQueries({ queryKey: keys.cities, exact: true })
    },
  })
}

export function useCreateBranch() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (input: BranchInput) => post<Branch>('/branches', input),
    onSuccess: (branch) => {
      qc.setQueryData(keys.branch(branch.code), branch)
      qc.setQueryData<Branch[]>(keys.branches, (old) => (old ? [...old.filter((b) => b.code !== branch.code), branch] : old))
      qc.invalidateQueries({ queryKey: keys.branches, exact: true })
    },
  })
}

export function useUpdateBranch(code: string) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (input: BranchInput) => patch<Branch>(`/branches/${code}`, input),
    onSuccess: (branch) => {
      qc.setQueryData(keys.branch(code), branch)
      qc.setQueryData<Branch[]>(keys.branches, (old) => old?.map((b) => (b.code === code ? branch : b)))
      qc.invalidateQueries({ queryKey: keys.branches, exact: true })
    },
  })
}
