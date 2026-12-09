'use client'

import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { del, get, patch, post, put } from '@/lib/api'
import type { AssignedBranch, CreateUserInput, ManagedUser, UpdateUserInput, UserPage } from '@/lib/types'

export const PAGE_SIZE = 20

export const userKeys = {
  page: (offset: number) => ['users', 'page', offset] as const,
  user: (code: string) => ['users', code] as const,
  branches: (code: string) => ['users', code, 'branches'] as const,
}

export const useUserPage = (offset: number) =>
  useQuery({
    queryKey: userKeys.page(offset),
    queryFn: () => get<UserPage>(`/users?limit=${PAGE_SIZE}&offset=${offset}`),
    placeholderData: keepPreviousData,
  })

export const useUser = (code: string) => useQuery({ queryKey: userKeys.user(code), queryFn: () => get<ManagedUser>(`/users/${code}`) })

export const useUserBranches = (code: string) =>
  useQuery({ queryKey: userKeys.branches(code), queryFn: () => get<AssignedBranch[]>(`/users/${code}/branches`) })

export function useCreateUser() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (input: CreateUserInput) => post<ManagedUser>('/users', input),
    onSuccess: (user) => {
      qc.setQueryData(userKeys.user(user.code), user)
      qc.invalidateQueries({ queryKey: ['users', 'page'] })
    },
  })
}

export function useUpdateUser(code: string) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (input: UpdateUserInput) => patch<ManagedUser>(`/users/${code}`, input),
    onSuccess: (user) => {
      qc.setQueryData(userKeys.user(code), user)
      qc.invalidateQueries({ queryKey: ['users', 'page'] })
      qc.invalidateQueries({ queryKey: ['me'] })
    },
  })
}

/** City and branch changes: refresh this user, the list, and the signed-in user's own branches. */
function useAssignment<V>(code: string, fn: (v: V) => Promise<unknown>) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: fn,
    onSettled: () => {
      qc.invalidateQueries({ queryKey: userKeys.user(code) })
      qc.invalidateQueries({ queryKey: userKeys.branches(code) })
      qc.invalidateQueries({ queryKey: ['users', 'page'] })
      qc.invalidateQueries({ queryKey: ['me'] })
    },
  })
}

export const useAssignCity = (code: string) =>
  useAssignment(code, (cityCode: string) => put<void>(`/users/${code}/city`, { cityCode }))
export const useAssignBranch = (code: string) =>
  useAssignment(code, (v: { branchCode: string; isDefault: boolean }) => post(`/users/${code}/branches`, v))
export const useSetDefaultBranch = (code: string) =>
  useAssignment(code, (branchCode: string) => put<void>(`/users/${code}/branches/default`, { branchCode }))
export const useRemoveBranch = (code: string) =>
  useAssignment(code, (branchCode: string) => del<void>(`/users/${code}/branches/${branchCode}`))
