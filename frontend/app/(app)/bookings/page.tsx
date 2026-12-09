'use client'

import { Suspense, useState } from 'react'
import { useRouter, useSearchParams } from 'next/navigation'
import { Plus } from 'lucide-react'
import { useAuth } from '@/lib/auth'
import { can } from '@/lib/permissions'
import { CLOSED_REQUEST } from '@/lib/bookings'
import { useRequests, useSummary } from '@/hooks/use-bookings'
import { NoAccess, PageHeader } from '@/components/app-shell'
import { Button } from '@/components/ui/button'
import { LoadingRows, QueryError } from '@/components/query-state'
import { Note, PillTabs, RequestCard } from '@/components/bookings/parts'
import { RequestPanel } from '@/components/bookings/request-panel'
import { NewRequestDialog } from '@/components/bookings/new-request-dialog'

const TABS = [
  { id: 'ALL', label: 'All requests' },
  { id: 'BR_PENDING_BID', label: 'Pending bid' },
  { id: 'BR_PENDING_APPROVAL', label: 'Pending approval' },
  { id: 'BR_VEHICLE_INFO_PENDING', label: 'Vehicle info pending' },
  { id: 'BR_CONFIRMED', label: 'Confirmed' },
  { id: 'CLOSED', label: 'Closed' },
]
const group = (s?: string | null) => (CLOSED_REQUEST.includes(s ?? '') ? 'CLOSED' : s)

function Board() {
  const router = useRouter()
  const sp = useSearchParams()
  const { user } = useAuth()
  const tab = sp.get('tab') ?? 'ALL'
  const open = sp.get('request')
  const creating = sp.get('new') === '1'
  const summary = useSummary()
  const list = useRequests(tab)
  const [flash, setFlash] = useState<string | null>(null)

  const go = (params: Record<string, string | null>) => {
    const next = new URLSearchParams(sp.toString())
    for (const [k, v] of Object.entries(params)) (v == null ? next.delete(k) : next.set(k, v))
    const q = next.toString()
    router.push(q ? `/bookings?${q}` : '/bookings', { scroll: false })
  }

  return (
    <>
      <PageHeader
        title="Bookings"
        description="Booking requests broadcast to vendors, their bids and approvals."
        actions={can(user?.role, 'bookings:create') && (
          <Button onClick={() => go({ new: '1', request: null })}><Plus /> New booking request</Button>
        )}
      />
      {flash && <Note tone="good">{flash}</Note>}
      <PillTabs value={tab} onChange={(id) => go({ tab: id === 'ALL' ? null : id, request: null })}
        tabs={TABS.map((t) => ({ ...t, count: summary.data?.[t.id] }))} />
      {list.isPending ? <LoadingRows /> : list.isError ? <QueryError error={list.error} what="view booking requests" /> : tab === 'ALL' ? (
        <div className="grid grid-flow-col auto-cols-[15rem] items-start gap-3 overflow-x-auto pb-2 xl:grid-flow-row xl:grid-cols-5">
          {TABS.slice(1).map((c) => {
            const items = list.data.filter((r) => group(r.statusCode) === c.id)
            return (
              <section key={c.id} aria-label={c.label} className="grid gap-2 rounded-xl bg-muted/70 p-2">
                <h3 className="flex items-center justify-between px-1 pt-0.5 text-[11px] font-semibold uppercase tracking-wider text-muted-foreground">
                  {c.label}<span className="rounded-full border bg-card px-1.5 text-[11px] tracking-normal text-foreground">{items.length}</span>
                </h3>
                {items.length ? items.map((r) => <RequestCard key={r.code} r={r} onOpen={() => go({ request: r.code })} />) : <p className="px-1 py-1.5 text-xs text-muted-foreground">Nothing here</p>}
              </section>
            )
          })}
        </div>
      ) : list.data.length === 0 ? (
        <div className="rounded-lg border border-dashed bg-card p-10 text-center text-sm text-muted-foreground">No requests in this status.</div>
      ) : (
        <div className="grid grid-cols-[repeat(auto-fill,minmax(260px,1fr))] gap-3">
          {list.data.map((r) => <RequestCard key={r.code} r={r} onOpen={() => go({ request: r.code })} />)}
        </div>
      )}
      {creating && (
        <NewRequestDialog onClose={() => go({ new: null })}
          onCreated={(code, vendors) => { setFlash(`${code} created and sent to ${vendors} vendor${vendors === 1 ? '' : 's'}.`); go({ new: null, request: code, tab: null }) }} />
      )}
      {open && <RequestPanel key={open} code={open} onClose={() => go({ request: null })} />}
    </>
  )
}

export default function BookingsPage() {
  const { user } = useAuth()
  if (!can(user?.role, 'bookings:read')) return <><PageHeader title="Bookings" /><NoAccess what="view booking requests" /></>
  return <Suspense><Board /></Suspense>
}
