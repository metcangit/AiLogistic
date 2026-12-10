'use client'

import { Suspense, useDeferredValue, useState } from 'react'
import { useRouter, useSearchParams } from 'next/navigation'
import { Plus } from 'lucide-react'
import { useAuth } from '@/lib/auth'
import { can } from '@/lib/permissions'
import { useBidConfig, useCustomers, useRequest, useRequests, useSummary, useVehicleTypes } from '@/hooks/use-bookings'
import { useBranches } from '@/hooks/use-locations'
import { NoAccess, PageHeader } from '@/components/app-shell'
import { Button } from '@/components/ui/button'
import { LoadingRows, QueryError } from '@/components/query-state'
import { Note, PillTabs, selectClass } from '@/components/bookings/parts'
import { PAGE_SIZE, Pager, RequestList } from '@/components/bookings/request-list'
import { Input } from '@/components/ui/input'
import { RequestPanel } from '@/components/bookings/request-panel'
import { NewRequestDialog } from '@/components/bookings/new-request-dialog'
import { ImportButton } from '@/components/import-button'
import { requestImport } from '@/lib/import-specs'

const TABS = [
  { id: 'ALL', label: 'All requests' },
  { id: 'BR_PENDING_BID', label: 'Pending' },
  { id: 'BR_PENDING_APPROVAL', label: 'Pending approval' },
  { id: 'BR_VEHICLE_INFO_PENDING', label: 'Vehicle info pending' },
  { id: 'BR_CONFIRMED', label: 'Confirmed' },
  { id: 'CLOSED', label: 'Closed' },
]
const CLOSED_FILTERS = [
  { id: '', label: 'All closed' },
  { id: 'BR_EXPIRED', label: 'Expired' },
  { id: 'BR_REJECTED', label: 'Rejected' },
  { id: 'BR_CANCELLED', label: 'Cancelled' },
]

function Board() {
  const router = useRouter()
  const sp = useSearchParams()
  const { user } = useAuth()
  const tab = sp.get('tab') ?? 'ALL'
  const closed = sp.get('closed') ?? ''
  const page = Math.max(1, Number(sp.get('page')) || 1)
  const open = sp.get('request')
  const creating = sp.get('new') === '1'
  const copyCode = sp.get('copy')
  const copy = useRequest(creating ? copyCode : null)
  const [search, setSearch] = useState('')
  const q = useDeferredValue(search.trim())
  const summary = useSummary()
  const branches = useBranches()
  const types = useVehicleTypes()
  const customers = useCustomers()
  const bidConfig = useBidConfig()
  const list = useRequests({ tab, closed, q, page, pageSize: PAGE_SIZE })
  const [flash, setFlash] = useState<string | null>(null)
  const requests = list.data?.data ?? []

  const go = (params: Record<string, string | null>) => {
    const next = new URLSearchParams(sp.toString())
    for (const [k, v] of Object.entries(params)) (v == null ? next.delete(k) : next.set(k, v))
    const query = next.toString()
    router.push(query ? `/bookings?${query}` : '/bookings', { scroll: false })
  }

  return (
    <>
      <PageHeader
        title="Bookings"
        description="Booking requests sent to vendors, their offers and approvals."
        actions={<>
          {can(user?.role, 'bookings:create') && <ImportButton spec={requestImport(branches.data, types.data, customers.data, bidConfig.data)} />}
          {can(user?.role, 'bookings:create') && (
            <Button onClick={() => go({ new: '1', request: null })}><Plus /> New booking request</Button>
          )}
        </>}
      />
      {flash && <Note tone="good">{flash}</Note>}
      <PillTabs value={tab} onChange={(id) => go({ tab: id === 'ALL' ? null : id, closed: null, page: null, request: null })}
        tabs={TABS.map((t) => ({ ...t, count: summary.data?.[t.id] }))} />
      <div className="mb-3 flex flex-wrap items-center gap-2">
        <Input type="search" className="max-w-sm" placeholder="Search by code or branch" aria-label="Search booking requests"
          value={search} onChange={(e) => { setSearch(e.target.value); if (page > 1) go({ page: null }) }} />
        {tab === 'CLOSED' && (
          <div className="w-44">
          <select className={selectClass} aria-label="Closed because" value={closed} onChange={(e) => go({ closed: e.target.value || null, page: null })}>
            {CLOSED_FILTERS.map((f) => <option key={f.id} value={f.id}>{f.label}</option>)}
          </select>
          </div>
        )}
      </div>
      {list.isPending ? <LoadingRows /> : list.isError ? <QueryError error={list.error} what="view booking requests" /> : requests.length === 0 ? (
        <div className="rounded-lg border border-dashed bg-card p-10 text-center text-sm text-muted-foreground">{q ? 'No request matches that search.' : 'No requests here.'}</div>
      ) : (
        <>
          <RequestList requests={requests} onOpen={(code) => go({ request: code })} />
          <Pager page={page} total={list.data.meta?.total ?? requests.length} onPage={(p) => go({ page: p === 1 ? null : String(p) })} />
        </>
      )}
      {creating && (!copyCode || copy.data || copy.isError) && (
        <NewRequestDialog key={copyCode ?? 'new'} copyFrom={copy.data} onClose={() => go({ new: null, copy: null })}
          onCreated={(code, vendors) => { setFlash(`${code} created and sent to ${vendors} vendor${vendors === 1 ? '' : 's'}.`); go({ new: null, copy: null, request: code, tab: null, page: null }) }} />
      )}
      {open && <RequestPanel key={open} code={open} onClose={() => go({ request: null })} onCopy={(code) => go({ request: null, new: '1', copy: code })} />}
    </>
  )
}

export default function BookingsPage() {
  const { user } = useAuth()
  if (!can(user?.role, 'bookings:read')) return <><PageHeader title="Bookings" /><NoAccess what="view booking requests" /></>
  return <Suspense><Board /></Suspense>
}
