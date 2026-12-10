'use client'

import { useRouter } from 'next/navigation'
import { useEffect } from 'react'
import { useAuth } from '@/lib/auth'
import { tabsFor } from '@/components/masters'
import { LoadingRows } from '@/components/query-state'

/** Opens the first settings screen this role can see. */
export default function SettingsPage() {
  const { user } = useAuth()
  const router = useRouter()
  useEffect(() => {
    if (user) router.replace(tabsFor('/settings', user.role)[0]?.href ?? '/account')
  }, [user, router])
  return <LoadingRows />
}
