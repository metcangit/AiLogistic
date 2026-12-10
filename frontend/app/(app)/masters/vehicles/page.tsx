'use client'

import Link from 'next/link'
import { useState } from 'react'
import { Plus } from 'lucide-react'
import { useAuth } from '@/lib/auth'
import { can } from '@/lib/permissions'
import { useCarriers, useCreateVehicle, useVehicles } from '@/hooks/use-fleet'
import { useVehicleTypes } from '@/hooks/use-bookings'
import { emptyVehicle, vehicleInput } from '@/lib/vehicle'
import { NoAccess, PageHeader } from '@/components/app-shell'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Card, CardContent } from '@/components/ui/card'
import { Field } from '@/components/ui/field'
import { StatusBadge } from '@/components/ui/badge'
import { LoadingRows, QueryError } from '@/components/query-state'
import { EmptyRow, ListToolbar, matchesStatus, Table, type StatusFilter } from '@/components/list-toolbar'
import { Note, problem, selectClass } from '@/components/bookings/parts'

const emptyForm = { ...emptyVehicle, carrierCode: '' }

export default function VehiclesPage() {
  const { user } = useAuth()
  const vehicles = useVehicles()
  const carriers = useCarriers()
  const types = useVehicleTypes()
  const create = useCreateVehicle()
  const [adding, setAdding] = useState(false)
  const [form, setForm] = useState(emptyForm)
  const [query, setQuery] = useState('')
  const [status, setStatus] = useState<StatusFilter>('all')
  const [msg, setMsg] = useState<{ tone: 'good' | 'error'; text: string } | null>(null)
  if (!can(user?.role, 'carriers:read')) return <><PageHeader title="Vehicles" /><NoAccess what="view vehicles" /></>

  const typeName = (code: string | null) => types.data?.find((t) => t.code === code)?.name ?? code ?? '—'
  const carrierName = (code: string | null) => carriers.data?.find((c) => c.code === code)?.name ?? code ?? '—'
  const q = query.trim().toLowerCase()
  const rows = (vehicles.data ?? []).filter(
    (v) => matchesStatus(v.isActive, status) && [v.registrationNumber, typeName(v.vehicleTypeCode), carrierName(v.carrierCode)].join(' ').toLowerCase().includes(q),
  )
  const set = (patch: Partial<typeof emptyForm>) => setForm({ ...form, ...patch })
  const ready = form.carrierCode && form.vehicleTypeCode && form.registrationNumber.trim()

  const save = (e: React.FormEvent) => {
    e.preventDefault()
    if (!ready) return
    create.mutate(
      { ...vehicleInput(form), carrierCode: form.carrierCode },
      {
        // The carrier stays selected so several of its vehicles can be added in a row.
        onSuccess: () => { setForm({ ...emptyForm, carrierCode: form.carrierCode }); setMsg({ tone: 'good', text: 'Vehicle added.' }) },
        onError: (err) => setMsg({ tone: 'error', text: problem(err) }),
      },
    )
  }

  return (
    <>
      <PageHeader
        title="Vehicles"
        description="Every vehicle, with its type and the carrier that owns it."
        actions={can(user?.role, 'vehicles:create') && <Button onClick={() => setAdding(!adding)} aria-expanded={adding}><Plus /> Add vehicle</Button>}
      />
      {msg && <Note tone={msg.tone}>{msg.text}</Note>}
      {adding && (
        <Card className="mb-4"><CardContent>
          <form onSubmit={save} className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
            <Field id="carrier" label="Carrier">
              <select className={selectClass} value={form.carrierCode} onChange={(e) => set({ carrierCode: e.target.value })}>
                <option value="">Choose a carrier</option>{carriers.data?.filter((c) => c.isActive !== false).map((c) => <option key={c.code} value={c.code}>{c.name}</option>)}
              </select>
            </Field>
            <Field id="type" label="Vehicle type">
              <select className={selectClass} value={form.vehicleTypeCode} onChange={(e) => set({ vehicleTypeCode: e.target.value })}>
                <option value="">Choose a type</option>{types.data?.map((t) => <option key={t.code} value={t.code}>{t.name}</option>)}
              </select>
            </Field>
            <Field id="registration" label="Registration number"><Input placeholder="MH 04 KL 2210" value={form.registrationNumber} onChange={(e) => set({ registrationNumber: e.target.value })} /></Field>
            <Field id="length" label="Length (m)"><Input type="number" min="0" step="any" value={form.length} onChange={(e) => set({ length: e.target.value })} /></Field>
            <Field id="breadth" label="Breadth (m)"><Input type="number" min="0" step="any" value={form.breadth} onChange={(e) => set({ breadth: e.target.value })} /></Field>
            <Field id="capacity" label="Capacity (tonnes)"><Input type="number" min="0" step="any" value={form.capacity} onChange={(e) => set({ capacity: e.target.value })} /></Field>
            <Field id="trailers" label="Trailer numbers, comma separated"><Input value={form.trailers} onChange={(e) => set({ trailers: e.target.value })} /></Field>
            <div className="flex items-end gap-2">
              <Button type="submit" disabled={!ready || create.isPending}>Save vehicle</Button>
              <Button type="button" variant="outline" onClick={() => setAdding(false)}>Close</Button>
            </div>
          </form>
        </CardContent></Card>
      )}
      {vehicles.isPending ? <LoadingRows /> : vehicles.isError ? <QueryError error={vehicles.error} what="view vehicles" /> : (
        <>
          <ListToolbar query={query} onQuery={setQuery} status={status} onStatus={setStatus} placeholder="Search registration, type or carrier" />
          <Table head={['Vehicle', 'Carrier', ['Size', 'hidden md:table-cell'], ['Capacity', 'hidden sm:table-cell'], 'Status']}>
            {rows.length === 0 && <EmptyRow cols={5}>{vehicles.data.length === 0 ? 'No vehicles yet.' : 'No vehicle matches.'}</EmptyRow>}
            {rows.map((v) => (
              <tr key={v.code} className="hover:bg-muted/40">
                <td className="px-4 py-3"><span className="font-mono">{v.registrationNumber}</span><div className="text-xs text-muted-foreground">{typeName(v.vehicleTypeCode)}</div></td>
                <td className="px-4 py-3">{v.carrierCode ? <Link href={`/carriers/${v.carrierCode}`} className="hover:text-primary hover:underline">{carrierName(v.carrierCode)}</Link> : '—'}</td>
                <td className="hidden px-4 py-3 md:table-cell">{v.length != null && v.breadth != null ? `${v.length} × ${v.breadth} m` : '—'}{!!v.trailerNumbers?.length && <div className="text-xs text-muted-foreground">Trailers {v.trailerNumbers.join(', ')}</div>}</td>
                <td className="hidden px-4 py-3 sm:table-cell">{v.capacity != null ? `${v.capacity} t` : '—'}</td>
                <td className="px-4 py-3"><StatusBadge active={v.isActive} /></td>
              </tr>
            ))}
          </Table>
        </>
      )}
    </>
  )
}
