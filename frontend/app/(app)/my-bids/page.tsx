'use client'

import { Suspense } from 'react'
import { useQuery } from '@tanstack/react-query'
import { useRouter, useSearchParams } from 'next/navigation'
import { get } from '@/lib/api'
import { useAuth } from '@/lib/auth'
import { can } from '@/lib/permissions'
import { CLOSED_BID } from '@/lib/bookings'
import { useMyBids } from '@/hooks/use-bookings'
import { NoAccess, PageHeader } from '@/components/app-shell'
import { LoadingRows, QueryError } from '@/components/query-state'
import { BidCard, PillTabs } from '@/components/bookings/parts'
import { BidPanel } from '@/components/bookings/bid-panel'

const TABS: { id: string; label: string; match: (s?: string | null) => boolean }[] = [
  { id: 'NEW', label: 'New requests', match: (s) => s === 'BB_PENDING' },
  { id: 'ACCEPTED', label: 'Accepted', match: (s) => s === 'BB_ACCEPTED' },
  { id: 'VEHICLE', label: 'Vehicle info due', match: (s) => s === 'BB_APPROVED' },
  { id: 'CONFIRMED', label: 'Confirmed', match: (s) => s === 'BB_CONFIRMED' },
  { id: 'CLOSED', label: 'Rejected and expired', match: (s) => CLOSED_BID.includes(s ?? '') },
]

function Inbox() {
  const router = useRouter()
  const sp = useSearchParams()
  const tab = sp.get('tab') ?? 'NEW'
  const open = sp.get('bid')
  const bids = useMyBids()
  const carrier = useQuery({ queryKey: ['fleet', 'me'], queryFn: () => get<{ code: string; name: string | null }>('/carriers/me'), retry: false })
  const t = TABS.find((x) => x.id === tab) ?? TABS[0]
  const rows = bids.data?.filter((b) => t.match(b.statusCode))
  const go = (params: Record<string, string | null>) => {
    const next = new URLSearchParams(sp.toString())
    for (const [k, v] of Object.entries(params)) (v == null ? next.delete(k) : next.set(k, v))
    router.push(`/my-bids?${next}`, { scroll: false })
  }

  return (
    <>
      <PageHeader
        title="My bids"
        description={carrier.data ? <>Requests sent to <b className="text-foreground">{carrier.data.name}</b>. You only see your own rates.</> : 'Requests sent to your fleet. You only see your own rates.'}
      />
      <PillTabs value={t.id} onChange={(id) => go({ tab: id, bid: null })}
        tabs={TABS.map((x) => ({ id: x.id, label: x.label, count: bids.data?.filter((b) => x.match(b.statusCode)).length }))} />
      {bids.isPending ? <LoadingRows /> : bids.isError ? <QueryError error={bids.error} what="view bids" /> : rows!.length === 0 ? (
        <div className="rounded-lg border border-dashed bg-card p-10 text-center text-sm text-muted-foreground">
          {t.id === 'NEW' ? 'No new requests for your fleet right now. New ones appear here automatically.' : 'Nothing in this list.'}
        </div>
      ) : (
        <div className="grid grid-cols-[repeat(auto-fill,minmax(260px,1fr))] gap-3">
          {rows!.map((b) => <BidCard key={b.code} b={b} onOpen={() => go({ bid: b.code })} />)}
        </div>
      )}
      {open && <BidPanel key={open} code={open} onClose={() => go({ bid: null })} />}
    </>
  )
}

export default function MyBidsPage() {
  const { user } = useAuth()
  if (!can(user?.role, 'bids:read_own')) return <><PageHeader title="My bids" /><NoAccess what="answer bids" /></>
  return <Suspense><Inbox /></Suspense>
}
