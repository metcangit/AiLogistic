'use client'

import Link from 'next/link'
import { useState } from 'react'
import { Pencil, Plus } from 'lucide-react'
import { useAuth } from '@/lib/auth'
import { can } from '@/lib/permissions'
import { useCarriers, useCreateVehicle, useUpdateVehicle, useVehicles } from '@/hooks/use-fleet'
import { useVehicleTypes } from '@/hooks/use-bookings'
import { choosableTypes, emptyVehicle, vehicleForm, vehicleInput, vehiclePatch } from '@/lib/vehicle'
import { ImportButton } from '@/components/import-button'
import { vehicleImport } from '@/lib/import-specs'
import { NoAccess, PageHeader } from '@/components/app-shell'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Card, CardContent } from '@/components/ui/card'
import { Field } from '@/components/ui/field'
import { StatusBadge } from '@/components/ui/badge'
import { LoadingRows, QueryError } from '@/components/query-state'
import { EmptyRow, ListToolbar, matchesStatus, Paged, Table, type StatusFilter } from '@/components/list-toolbar'
import { Note, problem, selectClass } from '@/components/bookings/parts'

const emptyForm = { ...emptyVehicle, carrierCode: '' }

export default function VehiclesPage() {
  const { user } = useAuth()
  const vehicles = useVehicles()
  const carriers = useCarriers()
  const types = useVehicleTypes()
  const create = useCreateVehicle()
  const update = useUpdateVehicle()
  const canEdit = can(user?.role, 'vehicles:update')
  // null: form closed; '': adding; a code: editing that vehicle.
  const [open, setOpen] = useState<string | null>(null)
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
  const editing = open ? vehicles.data?.find((v) => v.code === open) : undefined
  const fail = (err: unknown) => setMsg({ tone: 'error', text: problem(err) })
  const startAdd = () => { setForm(emptyForm); setMsg(null); setOpen(open === '' ? null : '') }
  const startEdit = (v: NonNullable<typeof editing>) => {
    setForm({ ...vehicleForm(v), carrierCode: v.carrierCode ?? '' })
    setMsg(null)
    setOpen(v.code)
    window.scrollTo({ top: 0, behavior: 'smooth' })
  }

  const save = (e: React.FormEvent) => {
    e.preventDefault()
    if (!ready) return
    if (editing) {
      update.mutate(
        { code: editing.code, ...vehiclePatch(form) },
        { onSuccess: () => { setOpen(null); setMsg({ tone: 'good', text: `${form.registrationNumber.trim()} saved.` }) }, onError: fail },
      )
      return
    }
    create.mutate(
      { ...vehicleInput(form), carrierCode: form.carrierCode },
      {
        // The carrier stays selected so several of its vehicles can be added in a row.
        onSuccess: () => { setForm({ ...emptyForm, carrierCode: form.carrierCode }); setMsg({ tone: 'good', text: 'Vehicle added.' }) },
        onError: fail,
      },
    )
  }

  return (
    <>
      <PageHeader
        title="Vehicles"
        description="Every vehicle, with its type and the carrier that owns it."
        actions={<>
          {can(user?.role, 'vehicles:create') && <ImportButton spec={vehicleImport(types.data, carriers.data)} />}
          {can(user?.role, 'vehicles:create') && <Button onClick={startAdd} aria-expanded={open === ''}><Plus /> Add vehicle</Button>}
        </>}
      />
      {msg && <Note tone={msg.tone}>{msg.text}</Note>}
      {open !== null && (
        <Card className="mb-4"><CardContent className="grid gap-3">
          <h2 className="text-sm font-semibold">{editing ? `Edit ${editing.registrationNumber ?? editing.code}` : 'Add vehicle'}</h2>
          <form onSubmit={save} className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
            <Field id="carrier" label="Carrier">
              {/* A vehicle stays with its carrier; editing does not move it. */}
              <select className={selectClass} value={form.carrierCode} disabled={!!editing} onChange={(e) => set({ carrierCode: e.target.value })}>
                <option value="">Choose a carrier</option>{carriers.data?.filter((c) => c.isActive !== false || c.code === form.carrierCode).map((c) => <option key={c.code} value={c.code}>{c.name}</option>)}
              </select>
            </Field>
            <Field id="type" label="Vehicle type">
              <select className={selectClass} value={form.vehicleTypeCode} onChange={(e) => set({ vehicleTypeCode: e.target.value })}>
                <option value="">Choose a type</option>{choosableTypes(types.data, [editing?.vehicleTypeCode]).map((t) => <option key={t.code} value={t.code}>{t.name}</option>)}
              </select>
            </Field>
            <Field id="registration" label="Registration number"><Input placeholder="MH 04 KL 2210" value={form.registrationNumber} onChange={(e) => set({ registrationNumber: e.target.value })} /></Field>
            <Field id="length" label="Length (m)"><Input type="number" min="0" step="any" value={form.length} onChange={(e) => set({ length: e.target.value })} /></Field>
            <Field id="breadth" label="Breadth (m)"><Input type="number" min="0" step="any" value={form.breadth} onChange={(e) => set({ breadth: e.target.value })} /></Field>
            <Field id="capacity" label="Capacity (tonnes)"><Input type="number" min="0" step="any" value={form.capacity} onChange={(e) => set({ capacity: e.target.value })} /></Field>
            <Field id="trailers" label="Trailer numbers, comma separated"><Input value={form.trailers} onChange={(e) => set({ trailers: e.target.value })} /></Field>
            <div className="flex items-end gap-2">
              <Button type="submit" disabled={!ready || create.isPending || update.isPending}>{editing ? 'Save changes' : 'Save vehicle'}</Button>
              <Button type="button" variant="outline" onClick={() => setOpen(null)}>{editing ? 'Cancel' : 'Close'}</Button>
              {/* On phones the list has no Switch button, so it is here. */}
              {editing && (
                <Button type="button" variant="ghost" className="sm:hidden" disabled={update.isPending}
                  onClick={() => update.mutate({ code: editing.code, isActive: editing.isActive === false }, { onSuccess: () => { setOpen(null); setMsg({ tone: 'good', text: `${editing.registrationNumber} switched ${editing.isActive === false ? 'on' : 'off'}.` }) }, onError: fail })}>
                  {editing.isActive === false ? 'Switch on' : 'Switch off'}
                </Button>
              )}
            </div>
          </form>
        </CardContent></Card>
      )}
      {vehicles.isPending ? <LoadingRows /> : vehicles.isError ? <QueryError error={vehicles.error} what="view vehicles" /> : (
        <>
          <ListToolbar query={query} onQuery={setQuery} status={status} onStatus={setStatus} placeholder="Search registration, type or carrier" />
          <Paged rows={rows} resetKey={[query, status]} noun="vehicles">{(pageRows) => (
          <Table head={['Vehicle', 'Carrier', ['Size', 'hidden md:table-cell'], ['Capacity', 'hidden sm:table-cell'], 'Status', ...(canEdit ? [['', 'hidden w-px sm:table-cell'] as [string, string]] : [])]}>
            {rows.length === 0 && <EmptyRow cols={canEdit ? 6 : 5}>{vehicles.data.length === 0 ? 'No vehicles yet.' : 'No vehicle matches.'}</EmptyRow>}
            {pageRows.map((v) => (
              <tr key={v.code} className="hover:bg-muted/40">
                <td className="px-4 py-3">{canEdit ? <button type="button" className="whitespace-nowrap text-left font-mono hover:text-primary hover:underline" onClick={() => startEdit(v)}>{v.registrationNumber}</button> : <span className="whitespace-nowrap font-mono">{v.registrationNumber}</span>}<div className="text-xs text-muted-foreground">{typeName(v.vehicleTypeCode)}</div></td>
                <td className="px-4 py-3">{v.carrierCode ? <Link href={`/carriers/${v.carrierCode}`} className="hover:text-primary hover:underline">{carrierName(v.carrierCode)}</Link> : '—'}</td>
                <td className="hidden px-4 py-3 md:table-cell">{v.length != null && v.breadth != null ? `${v.length} × ${v.breadth} m` : '—'}{!!v.trailerNumbers?.length && <div className="text-xs text-muted-foreground">Trailers {v.trailerNumbers.join(', ')}</div>}</td>
                <td className="hidden px-4 py-3 sm:table-cell">{v.capacity != null ? `${v.capacity} t` : '—'}</td>
                <td className="px-4 py-3"><StatusBadge active={v.isActive} /></td>
                {canEdit && (
                  <td className="hidden px-4 py-2 sm:table-cell">{/* Hidden on phones: the name opens the edit form, which has Switch too. */}<div className="flex justify-end gap-1">
                    <Button size="sm" variant="ghost" aria-label={`Edit ${v.registrationNumber}`} onClick={() => startEdit(v)}><Pencil /> Edit</Button>
                    <Button size="sm" variant="ghost" disabled={update.isPending}
                      onClick={() => update.mutate({ code: v.code, isActive: v.isActive === false }, { onSuccess: () => setMsg({ tone: 'good', text: `${v.registrationNumber} switched ${v.isActive === false ? 'on' : 'off'}.` }), onError: fail })}>
                      {v.isActive === false ? 'Switch on' : 'Switch off'}
                    </Button>
                  </div></td>
                )}
              </tr>
            ))}
          </Table>
          )}</Paged>
        </>
      )}
    </>
  )
}
