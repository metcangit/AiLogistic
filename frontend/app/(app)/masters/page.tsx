'use client'

import { useRouter } from 'next/navigation'
import { useEffect } from 'react'
import { useAuth } from '@/lib/auth'
import { tabsFor } from '@/components/masters'
import { LoadingRows } from '@/components/query-state'

/** Opens the first master screen this role can see. */
export default function MastersPage() {
  const { user } = useAuth()
  const router = useRouter()
  useEffect(() => {
    if (user) router.replace(tabsFor('/masters', user.role)[0]?.href ?? '/account')
  }, [user, router])
  return <LoadingRows />
}
