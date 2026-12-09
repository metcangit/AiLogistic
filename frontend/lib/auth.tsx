'use client'

import { createContext, useCallback, useContext, useEffect, useMemo, useState } from 'react'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import * as client from './api'
import type { BranchProfile, Me, User } from './types'

type Status = 'loading' | 'signed-in' | 'signed-out'

interface AuthValue {
  status: Status
  /** True when the user pressed Sign out (vs. a session that expired). */
  signedOutByUser: boolean
  user: User | null
  /** Branches assigned to the signed-in user (empty for users with none, e.g. a fresh admin). */
  branches: BranchProfile[]
  /** The branch requests are made for: the user's pick, else their default. */
  activeBranch: BranchProfile | null
  switchBranch: (code: string) => void
  login: (email: string, password: string) => Promise<User>
  logout: () => Promise<void>
  logoutAll: () => Promise<void>
}

const AuthContext = createContext<AuthValue | null>(null)

export function AuthProvider({ children }: { children: React.ReactNode }) {
  const [status, setStatus] = useState<Status>('loading')
  const [user, setUser] = useState<User | null>(null)
  const [signedOutByUser, setSignedOutByUser] = useState(false)
  const [picked, setPicked] = useState<string | null>(() => client.getActiveBranch())
  const queryClient = useQueryClient()

  useEffect(() => {
    client.setSessionListener((s) => {
      setUser(s?.user ?? null)
      setStatus(s ? 'signed-in' : 'signed-out')
      if (!s) queryClient.clear()
    })
    // Restore the session after a reload: only possible while the refresh cookie exists.
    if (client.hasSessionHint()) {
      client.refresh().catch(() => setStatus('signed-out'))
    } else {
      setStatus('signed-out')
    }
    return () => client.setSessionListener(null)
  }, [queryClient])

  // Refresh doesn't return branches, so the branch context always comes from /auth/me.
  const me = useQuery({
    queryKey: ['me'],
    queryFn: () => client.get<Me>('/auth/me'),
    enabled: status === 'signed-in',
    staleTime: 60_000,
  })

  const branches = useMemo(() => me.data?.branches ?? [], [me.data])
  const activeBranch =
    branches.find((b) => b.code === picked) ?? branches.find((b) => b.isDefault) ?? null

  useEffect(() => {
    // Forget a saved branch the user no longer has.
    if (me.data && picked && !me.data.branches.some((b) => b.code === picked)) {
      client.setActiveBranch(null)
      setPicked(null)
    }
  }, [me.data, picked])

  const switchBranch = useCallback(
    (code: string) => {
      client.setActiveBranch(code)
      setPicked(code)
      queryClient.invalidateQueries()
    },
    [queryClient],
  )

  const login = useCallback(async (email: string, password: string) => {
    const session = await client.login(email, password)
    setSignedOutByUser(false)
    return session.user
  }, [])
  const logout = useCallback(() => {
    setSignedOutByUser(true)
    return client.logout()
  }, [])
  const logoutAll = useCallback(async () => {
    setSignedOutByUser(true)
    try {
      await client.logoutAll()
    } catch (e) {
      setSignedOutByUser(false)
      throw e
    }
  }, [])

  const value = useMemo(
    () => ({ status, signedOutByUser, user: me.data?.user ?? user, branches, activeBranch, switchBranch, login, logout, logoutAll }),
    [status, signedOutByUser, user, me.data, branches, activeBranch, switchBranch, login, logout, logoutAll],
  )
  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>
}

export function useAuth() {
  const ctx = useContext(AuthContext)
  if (!ctx) throw new Error('useAuth must be used inside <AuthProvider>')
  return ctx
}
