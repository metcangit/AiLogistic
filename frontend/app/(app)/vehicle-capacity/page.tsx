'use client'

import { useState } from 'react'
import { Plus, Search } from 'lucide-react'
import { useAuth } from '@/lib/auth'
import { can } from '@/lib/permissions'
import { useVehicleTypes } from '@/hooks/use-bookings'
import { useCarriers } from '@/hooks/use-fleet'
import { useAddCapacity, useCapacities, useRemoveCapacity, useUpdateCapacity, type Capacity } from '@/hooks/use-capacities'
import { ImportButton } from '@/components/import-button'
import { capacityImport } from '@/lib/import-specs'
import { NoAccess, PageHeader } from '@/components/app-shell'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Card, CardContent } from '@/components/ui/card'
import { Field } from '@/components/ui/field'
import { LoadingRows, QueryError } from '@/components/query-state'
import { EmptyRow, Paged, Table } from '@/components/list-toolbar'
import { Note, problem, selectClass } from '@/components/bookings/parts'
import { FILTER_WINDOW_DAYS, isoDay } from '@/lib/dates'

const empty = { carrierCode: '', vehicleTypeCode: '', fromDate: '', toDate: '', count: '' }
const noFilters = { carrierCode: '', vehicleTypeCode: '', from: '', to: '', includePast: false }
// The list opens on current and upcoming capacity for the next month; Clear filters shows every date.
const defaultFilters = () => ({ ...noFilters, from: isoDay(), to: isoDay(FILTER_WINDOW_DAYS) })


const showDay = (iso: string | null) =>
  iso ? new Date(`${iso}T00:00:00`).toLocaleDateString('en-GB', { day: 'numeric', month: 'short', year: 'numeric' }) : '—'

export default function VehicleCapacityPage() {
  const { user } = useAuth()
  const role = user?.role
  // Vendors and field executives only ever see their own carrier, so there is no carrier to pick.
  const ownCarrierOnly = role === 'vendor' || role === 'driver'
  const canRead = can(role, 'capacities:read')
  const filterCarrier = canRead && !ownCarrierOnly && can(role, 'carriers:read')
  const [filters, setFilters] = useState(defaultFilters)
  const dateError = filters.from && filters.to && filters.to < filters.from
    ? 'To date must be on or after From date.' : undefined
  const capacities = useCapacities({ ...filters, carrierCode: filterCarrier ? filters.carrierCode : '' }, canRead && !dateError)
  const types = useVehicleTypes()
  const pickCarrier = !ownCarrierOnly && can(role, 'capacities:create')
  const carriers = useCarriers(pickCarrier || filterCarrier)
  const add = useAddCapacity()
  const update = useUpdateCapacity()
  const remove = useRemoveCapacity()
  const [form, setForm] = useState(empty)
  const [editing, setEditing] = useState<string | null>(null) // code being edited, '' for a new entry
  const [removing, setRemoving] = useState<string | null>(null)
  const [query, setQuery] = useState('')
  const [msg, setMsg] = useState<{ tone: 'good' | 'error'; text: string } | null>(null)
  if (!canRead) return <><PageHeader title="Vehicle capacity" /><NoAccess what="view vehicle capacity" /></>

  const today = isoDay()
  const tomorrow = isoDay(1)
  const set = (patch: Partial<typeof empty>) => setForm({ ...form, ...patch })
  const q = query.trim().toLowerCase()
  const hasFilters = !!q || Object.values(filters).some(Boolean)
  const setFilter = (patch: Partial<typeof noFilters>) => setFilters((current) => ({ ...current, ...patch }))
  const rows = (capacities.data ?? []).filter((c) => [c.carrierName, c.vehicleTypeName, c.code].join(' ').toLowerCase().includes(q))
  const ready =
    (!pickCarrier || form.carrierCode) && form.vehicleTypeCode && form.fromDate >= tomorrow && form.toDate >= form.fromDate && Number(form.count) >= 1

  const open = (c?: Capacity) => {
    setMsg(null)
    setEditing(c?.code ?? '')
    setForm(c ? { carrierCode: c.carrierCode ?? '', vehicleTypeCode: c.vehicleTypeCode ?? '', fromDate: c.fromDate ?? '', toDate: c.toDate ?? '', count: String(c.count ?? '') }
      : { ...empty, fromDate: tomorrow, toDate: tomorrow }) // new entries start on the first allowed day
  }
  const fail = (e: unknown) => setMsg({ tone: 'error', text: problem(e) })

  const save = (e: React.FormEvent) => {
    e.preventDefault()
    if (!ready) return
    const body = {
      carrierCode: pickCarrier ? form.carrierCode : undefined,
      vehicleTypeCode: form.vehicleTypeCode, fromDate: form.fromDate, toDate: form.toDate, count: Number(form.count),
    }
    if (editing) {
      update.mutate({ ...body, code: editing }, { onSuccess: () => { setEditing(null); setMsg({ tone: 'good', text: 'Capacity updated.' }) }, onError: fail })
    } else {
      // Dates and carrier stay filled in so the next vehicle type can be added straight away.
      add.mutate(body, { onSuccess: () => { setForm({ ...form, vehicleTypeCode: '', count: '' }); setMsg({ tone: 'good', text: 'Capacity added.' }) }, onError: fail })
    }
  }

  return (
    <>
      <PageHeader
        title="Vehicle capacity"
        description={ownCarrierOnly ? 'How many vehicles you can give, by type and dates.' : 'How many vehicles each carrier can give, by type and dates.'}
        actions={<>
          {can(role, 'capacities:create') && <ImportButton spec={capacityImport(types.data, carriers.data, pickCarrier)} />}
          {can(role, 'capacities:create') && <Button onClick={() => open()}><Plus /> Add capacity</Button>}
        </>}
      />
      {msg && <Note tone={msg.tone}>{msg.text}</Note>}
      {editing !== null && (
        <Card className="mb-4"><CardContent className="grid gap-3">
          <h2 className="text-sm font-semibold">{editing ? `Edit ${editing}` : 'New capacity'}</h2>
          <form onSubmit={save} className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
            {pickCarrier && (
              <Field id="carrier" label="Carrier">
                <select className={selectClass} value={form.carrierCode} disabled={!!editing} onChange={(e) => set({ carrierCode: e.target.value })}>
                  <option value="">Choose a carrier</option>{carriers.data?.filter((c) => c.isActive !== false).map((c) => <option key={c.code} value={c.code}>{c.name}</option>)}
                </select>
              </Field>
            )}
            <Field id="type" label="Vehicle type">
              <select className={selectClass} value={form.vehicleTypeCode} onChange={(e) => set({ vehicleTypeCode: e.target.value })}>
                <option value="">Choose a type</option>{types.data?.filter((t) => t.isActive !== false).map((t) => <option key={t.code} value={t.code}>{t.name}</option>)}
              </select>
            </Field>
            <Field id="count" label="Number of vehicles"><Input type="number" min="1" max="10000" step="1" value={form.count} onChange={(e) => set({ count: e.target.value })} /></Field>
            <Field id="from" label="From date" hint="Future dates only"><Input type="date" min={tomorrow} value={form.fromDate} onChange={(e) => set({ fromDate: e.target.value })} /></Field>
            <Field id="to" label="To date"><Input type="date" min={form.fromDate || tomorrow} value={form.toDate} onChange={(e) => set({ toDate: e.target.value })} /></Field>
            <div className="flex items-end gap-2">
              <Button type="submit" disabled={!ready || add.isPending || update.isPending}>{editing ? 'Save changes' : 'Save capacity'}</Button>
              <Button type="button" variant="outline" onClick={() => setEditing(null)}>Close</Button>
            </div>
          </form>
        </CardContent></Card>
      )}
      <div className="mb-4 flex flex-wrap items-center gap-3">
        <div className="relative min-w-56 flex-1 sm:max-w-sm">
          <Search className="pointer-events-none absolute left-3 top-1/2 size-4 -translate-y-1/2 text-muted-foreground" />
          <Input type="search" className="pl-9" aria-label="Search carrier or vehicle type" placeholder="Search carrier or vehicle type" value={query} onChange={(e) => setQuery(e.target.value)} />
        </div>
        <label className="flex items-center gap-2 text-sm text-muted-foreground">
          <input type="checkbox" className="size-4 accent-[var(--primary)]" checked={filters.includePast} onChange={(e) => setFilter(e.target.checked ? { includePast: true, from: '' } : { includePast: false, from: filters.from || isoDay() })} />
          Show past dates
        </label>
        {hasFilters && <Button variant="ghost" onClick={() => { setFilters(noFilters); setQuery('') }}>Clear filters</Button>}
      </div>
      <div className="mb-4 grid max-w-4xl gap-3 sm:grid-cols-2 lg:grid-cols-4">
        {filterCarrier && (
          <Field id="filter-capacity-carrier" label="Carrier">
            <select className={selectClass} value={filters.carrierCode} onChange={(e) => setFilter({ carrierCode: e.target.value })}>
              <option value="">All carriers</option>
              {carriers.data?.map((carrier) => <option key={carrier.code} value={carrier.code}>{carrier.name ?? carrier.code}</option>)}
            </select>
          </Field>
        )}
        <Field id="filter-capacity-type" label="Vehicle type">
          <select className={selectClass} value={filters.vehicleTypeCode} onChange={(e) => setFilter({ vehicleTypeCode: e.target.value })}>
            <option value="">All vehicle types</option>
            {types.data?.map((type) => <option key={type.code} value={type.code}>{type.name ?? type.code}</option>)}
          </select>
        </Field>
        <Field id="filter-capacity-from" label="From date">
          <Input type="date" value={filters.from} onChange={(e) => setFilter({ from: e.target.value })} />
        </Field>
        <Field id="filter-capacity-to" label="To date" error={dateError}>
          <Input type="date" min={filters.from || undefined} value={filters.to} onChange={(e) => setFilter({ to: e.target.value })} />
        </Field>
      </div>
      {dateError ? null : capacities.isPending ? <LoadingRows /> : capacities.isError ? <QueryError error={capacities.error} what="view vehicle capacity" /> : (
        <Paged rows={rows} resetKey={[q, filters]} noun="entries">{(pageRows) => (
        <Table head={['Vehicle type', ['Carrier', 'hidden sm:table-cell'], 'Dates', 'Vehicles', '']}>
          {rows.length === 0 && <EmptyRow cols={5}>{hasFilters ? 'No capacity matches these filters.' : 'No current or upcoming capacity.'}</EmptyRow>}
          {pageRows.map((c) => {
            const started = (c.fromDate ?? '') <= today
            const over = (c.toDate ?? '') < today
            return (
              <tr key={c.code} className="hover:bg-muted/40">
                <td className="px-4 py-3">{c.vehicleTypeName ?? c.vehicleTypeCode}<div className="text-xs text-muted-foreground sm:hidden">{c.carrierName}</div></td>
                <td className="hidden px-4 py-3 sm:table-cell">{c.carrierName ?? c.carrierCode}</td>
                <td className="px-4 py-3">{showDay(c.fromDate)} <span className="text-muted-foreground">to</span> {showDay(c.toDate)}</td>
                <td className="px-4 py-3 font-semibold">{c.count}</td>
                <td className="px-4 py-3 text-right">
                  {removing === c.code ? (
                    <span className="inline-flex flex-wrap items-center justify-end gap-1">
                      <Button size="sm" variant="destructive" disabled={remove.isPending}
                        onClick={() => remove.mutate(c.code, { onSuccess: () => { setRemoving(null); setEditing(null); setMsg({ tone: 'good', text: 'Capacity removed.' }) }, onError: fail })}>
                        Confirm remove
                      </Button>
                      <Button size="sm" variant="ghost" onClick={() => setRemoving(null)}>Keep</Button>
                    </span>
                  ) : (
                    <span className="inline-flex flex-wrap justify-end gap-1 sm:flex-nowrap">
                      {!started && can(role, 'capacities:update') && <Button size="sm" variant="ghost" aria-label={`Edit ${c.code}`} onClick={() => open(c)}>Edit</Button>}
                      {!over && can(role, 'capacities:delete') && <Button size="sm" variant="ghost" aria-label={`Remove ${c.code}`} onClick={() => setRemoving(c.code)}>Remove</Button>}
                    </span>
                  )}
                </td>
              </tr>
            )
          })}
        </Table>
        )}</Paged>
      )}
    </>
  )
}
