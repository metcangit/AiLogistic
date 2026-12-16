'use client'

import { Suspense, useDeferredValue, useState } from 'react'
import { useSearchParams } from 'next/navigation'
import { pushQuery } from '@/lib/url'
import { FILTER_WINDOW_DAYS, isoDay } from '@/lib/dates'
import { Filter, Plus, X } from 'lucide-react'
import { useAuth } from '@/lib/auth'
import { can } from '@/lib/permissions'
import { NO_FILTERS, useBidConfig, useCustomers, useRequest, useRequests, useSummary, useVehicleTypes, type RequestFilters } from '@/hooks/use-bookings'
import { useBookingTypes } from '@/hooks/use-booking-types'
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
  { id: 'BR_PENDING_ALLOCATION', label: 'Ready for allocation' },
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
  // The filter lists live in the address (bookmarkable); the customer box waits for typing to pause.
  const urlFilters: RequestFilters = {
    origin: sp.get('origin') ?? '', destination: sp.get('destination') ?? '', vehicleType: sp.get('vehicleType') ?? '',
    bookingType: sp.get('bookingType') ?? '', customer: '',
    // Pickup dates default to a month either side of today; an empty value in the address means "any date".
    from: sp.get('from') ?? isoDay(-FILTER_WINDOW_DAYS), to: sp.get('to') ?? isoDay(FILTER_WINDOW_DAYS),
  }
  const [customerText, setCustomerText] = useState(sp.get('customer') ?? '')
  const customer = useDeferredValue(customerText.trim())
  const filters = { ...urlFilters, customer }
  const activeFilters = Object.values(filters).filter(Boolean).length
  const [showFilters, setShowFilters] = useState(['origin', 'destination', 'vehicleType', 'bookingType', 'customer', 'from', 'to'].some((k) => sp.get(k)))
  const bookingTypes = useBookingTypes(false, can(user?.role, 'booking_types:read'))
  const summary = useSummary()
  const branches = useBranches()
  const types = useVehicleTypes()
  const customers = useCustomers()
  const bidConfig = useBidConfig()
  const list = useRequests({ tab, closed, q, page, pageSize: PAGE_SIZE, filters })
  const [flash, setFlash] = useState<string | null>(null)
  const requests = list.data?.data ?? []

  const go = (params: Record<string, string | null>) => {
    const next = new URLSearchParams(sp.toString())
    for (const [k, v] of Object.entries(params)) (v == null ? next.delete(k) : next.set(k, v))
    pushQuery('/bookings', next)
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
        <Input type="search" className="max-w-sm" placeholder="Search by code, branch or customer" aria-label="Search booking requests"
          value={search} onChange={(e) => { setSearch(e.target.value); if (page > 1) go({ page: null }) }} />
        <Button type="button" variant="outline" aria-expanded={showFilters} onClick={() => setShowFilters(!showFilters)}>
          <Filter /> Filters{activeFilters > 0 && <span className="rounded-full bg-primary px-1.5 text-xs text-primary-foreground">{activeFilters}</span>}
        </Button>
        {tab === 'CLOSED' && (
          <div className="w-44">
          <select className={selectClass} aria-label="Closed because" value={closed} onChange={(e) => go({ closed: e.target.value || null, page: null })}>
            {CLOSED_FILTERS.map((f) => <option key={f.id} value={f.id}>{f.label}</option>)}
          </select>
          </div>
        )}
      </div>
      {showFilters && (
        <div className="mb-3 grid gap-3 rounded-lg border bg-card p-3 sm:grid-cols-2 lg:grid-cols-4" role="group" aria-label="Filters">
          <FilterSelect label="Origin branch" value={filters.origin} onChange={(v) => go({ origin: v || null, page: null })}
            options={(branches.data ?? []).map((b) => [b.code, b.name ?? b.code])} />
          <FilterSelect label="Destination branch" value={filters.destination} onChange={(v) => go({ destination: v || null, page: null })}
            options={(branches.data ?? []).map((b) => [b.code, b.name ?? b.code])} />
          <FilterSelect label="Vehicle type" value={filters.vehicleType} onChange={(v) => go({ vehicleType: v || null, page: null })}
            options={(types.data ?? []).map((t) => [t.code, t.name ?? t.code])} />
          <FilterSelect label="Booking type" value={filters.bookingType} onChange={(v) => go({ bookingType: v || null, page: null })}
            options={[['NONE', 'System defaults'], ...(bookingTypes.data ?? []).map((t) => [t.code, t.name ?? t.code] as [string, string])]} />
          <label className="grid gap-1 text-xs text-muted-foreground">Customer
            <Input value={customerText} placeholder="Part of the name" onChange={(e) => { setCustomerText(e.target.value); if (page > 1) go({ page: null }) }} />
          </label>
          <label className="grid gap-1 text-xs text-muted-foreground">Pickup from
            <Input type="date" value={filters.from} max={filters.to || undefined} onChange={(e) => go({ from: e.target.value, page: null })} />
          </label>
          <label className="grid gap-1 text-xs text-muted-foreground">Pickup to
            <Input type="date" value={filters.to} min={filters.from || undefined} onChange={(e) => go({ to: e.target.value, page: null })} />
          </label>
          <div className="flex items-end">
            <Button type="button" variant="ghost" disabled={activeFilters === 0}
              onClick={() => { setCustomerText(''); go({ origin: null, destination: null, vehicleType: null, bookingType: null, from: '', to: '', page: null }) }}>
              <X /> Clear filters
            </Button>
          </div>
        </div>
      )}
      {list.isPending ? <LoadingRows /> : list.isError ? <QueryError error={list.error} what="view booking requests" /> : requests.length === 0 ? (
        <div className="rounded-lg border border-dashed bg-card p-10 text-center text-sm text-muted-foreground">{q ? 'No request matches that search.' : activeFilters ? 'No request matches these filters.' : 'No requests here.'}</div>
      ) : (
        <>
          <RequestList requests={requests} onOpen={(code) => go({ request: code })} />
          <Pager page={page} total={list.data.meta?.total ?? requests.length} onPage={(p) => go({ page: p === 1 ? null : String(p) })} />
        </>
      )}
      {creating && (!copyCode || copy.data || copy.isError) && (
        <NewRequestDialog key={copyCode ?? 'new'} copyFrom={copy.data} onClose={() => go({ new: null, copy: null })}
          onCreated={(request) => {
            const vendors = request.bids?.length ?? 0
            setFlash(request.statusCode === 'BR_PENDING_ALLOCATION'
              ? `${request.code} created and ready for allocation.`
              : `${request.code} created and sent to ${vendors} vendor${vendors === 1 ? '' : 's'}.`)
            go({ new: null, copy: null, request: request.code, tab: null, page: null })
          }} />
      )}
      {open && <RequestPanel key={open} code={open} onClose={() => go({ request: null })} onCopy={(code) => go({ request: null, new: '1', copy: code })} />}
    </>
  )
}

function FilterSelect({ label, value, onChange, options }: { label: string; value: string; onChange: (v: string) => void; options: [string, string][] }) {
  return (
    <label className="grid gap-1 text-xs text-muted-foreground">{label}
      <select className={selectClass} value={value} onChange={(e) => onChange(e.target.value)}>
        <option value="">All</option>
        {options.map(([code, name]) => <option key={code} value={code}>{name}</option>)}
      </select>
    </label>
  )
}

export default function BookingsPage() {
  const { user } = useAuth()
  if (!can(user?.role, 'bookings:read')) return <><PageHeader title="Bookings" /><NoAccess what="view booking requests" /></>
  return <Suspense><Board /></Suspense>
}
