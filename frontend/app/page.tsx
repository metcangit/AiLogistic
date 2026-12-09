'use client'

import { useEffect } from 'react'
import { useRouter } from 'next/navigation'
import { useAuth } from '@/lib/auth'
import { homeFor } from '@/lib/permissions'

/** Sends each role to its own start page: bookings for the dispatcher side, bids for vendors. */
export default function Home() {
  const { status, user } = useAuth()
  const router = useRouter()
  useEffect(() => {
    if (status === 'signed-out') router.replace('/login')
    if (status === 'signed-in' && user) router.replace(homeFor(user.role))
  }, [status, user, router])
  return <div className="grid min-h-dvh place-items-center text-sm text-muted-foreground">Loading…</div>
}
