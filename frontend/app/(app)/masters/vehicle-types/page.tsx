'use client'

import { useState } from 'react'
import { Pencil, Plus } from 'lucide-react'
import { useAuth } from '@/lib/auth'
import { can } from '@/lib/permissions'
import { useCreateVehicleType, useUpdateVehicleType } from '@/hooks/use-fleet'
import { useVehicleTypes } from '@/hooks/use-bookings'
import { ImportButton } from '@/components/import-button'
import { vehicleTypeImport } from '@/lib/import-specs'
import { PageHeader } from '@/components/app-shell'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Card, CardContent } from '@/components/ui/card'
import { Field } from '@/components/ui/field'
import { StatusBadge } from '@/components/ui/badge'
import { LoadingRows, QueryError } from '@/components/query-state'
import { EmptyRow, Paged, Table } from '@/components/list-toolbar'
import { Note, problem } from '@/components/bookings/parts'

const emptyForm = { name: '', description: '' }

export default function VehicleTypesPage() {
  const { user } = useAuth()
  const types = useVehicleTypes()
  const create = useCreateVehicleType()
  const update = useUpdateVehicleType()
  const canEdit = can(user?.role, 'vehicle_types:update')
  // null: form closed; '': adding; a code: editing that type.
  const [open, setOpen] = useState<string | null>(null)
  const [form, setForm] = useState(emptyForm)
  const [msg, setMsg] = useState<{ tone: 'good' | 'error'; text: string } | null>(null)
  const fail = (err: unknown) => setMsg({ tone: 'error', text: problem(err) })
  const editing = open ? types.data?.find((t) => t.code === open) : undefined

  const startAdd = () => { setForm(emptyForm); setMsg(null); setOpen(open === '' ? null : '') }
  const startEdit = (code: string) => {
    const t = types.data?.find((x) => x.code === code)
    setForm({ name: t?.name ?? '', description: t?.description ?? '' })
    setMsg(null)
    setOpen(code)
  }

  const save = (e: React.FormEvent) => {
    e.preventDefault()
    if (!form.name.trim()) return
    if (editing) {
      update.mutate(
        { code: editing.code, name: form.name, description: form.description.trim() || null },
        { onSuccess: () => { setOpen(null); setMsg({ tone: 'good', text: `${form.name.trim()} saved.` }) }, onError: fail },
      )
      return
    }
    create.mutate(
      { name: form.name, ...(form.description.trim() ? { description: form.description } : {}) },
      { onSuccess: () => { setForm(emptyForm); setMsg({ tone: 'good', text: 'Vehicle type added.' }) }, onError: fail },
    )
  }

  return (
    <>
      <PageHeader
        title="Vehicle types"
        description="The kinds of vehicle a booking can ask for. A switched-off type can no longer be chosen for new requests, vehicles or carriers."
        actions={<>
          {can(user?.role, 'vehicle_types:create') && <ImportButton spec={vehicleTypeImport()} />}
          {can(user?.role, 'vehicle_types:create') && <Button onClick={startAdd} aria-expanded={open === ''}><Plus /> Add vehicle type</Button>}
        </>}
      />
      {msg && <Note tone={msg.tone}>{msg.text}</Note>}
      {open !== null && (
        <Card className="mb-4"><CardContent className="grid gap-3">
          <h2 className="text-sm font-semibold">{editing ? `Edit ${editing.name ?? editing.code}` : 'Add vehicle type'}</h2>
          <form onSubmit={save} className="grid gap-4 sm:grid-cols-[1fr_2fr_auto] sm:items-end">
            <Field id="name" label="Name"><Input placeholder="Truck 24 ft" value={form.name} onChange={(e) => setForm({ ...form, name: e.target.value })} /></Field>
            <Field id="description" label="Description (optional)"><Input value={form.description} onChange={(e) => setForm({ ...form, description: e.target.value })} /></Field>
            <div className="flex gap-2">
              <Button type="submit" disabled={!form.name.trim() || create.isPending || update.isPending}>{editing ? 'Save changes' : 'Save type'}</Button>
              <Button type="button" variant="outline" onClick={() => setOpen(null)}>{editing ? 'Cancel' : 'Close'}</Button>
              {/* On phones the list has no Switch button, so it is here. */}
              {editing && (
                <Button type="button" variant="ghost" className="sm:hidden" disabled={update.isPending}
                  onClick={() => update.mutate({ code: editing.code, isActive: editing.isActive === false }, { onSuccess: () => { setOpen(null); setMsg({ tone: 'good', text: `${editing.name} switched ${editing.isActive === false ? 'on' : 'off'}.` }) }, onError: fail })}>
                  {editing.isActive === false ? 'Switch on' : 'Switch off'}
                </Button>
              )}
            </div>
          </form>
        </CardContent></Card>
      )}
      {types.isPending ? <LoadingRows /> : types.isError ? <QueryError error={types.error} what="view vehicle types" /> : (
        <Paged rows={types.data} noun="vehicle types">{(pageRows) => (
        <Table head={['Vehicle type', ['Code', 'hidden sm:table-cell'], 'Status', ...(canEdit ? [['', 'hidden w-px sm:table-cell'] as [string, string]] : [])]}>
          {types.data.length === 0 && <EmptyRow cols={canEdit ? 4 : 3}>No vehicle types yet.</EmptyRow>}
          {pageRows.map((t) => (
            <tr key={t.code} className="hover:bg-muted/40">
              <td className="px-4 py-3">{canEdit ? <button type="button" className="text-left font-medium hover:text-primary hover:underline" onClick={() => startEdit(t.code)}>{t.name}</button> : <span className="font-medium">{t.name}</span>}{t.description && <div className="text-xs text-muted-foreground">{t.description}</div>}</td>
              <td className="hidden px-4 py-3 font-mono text-xs text-muted-foreground sm:table-cell">{t.code}</td>
              <td className="px-4 py-3"><StatusBadge active={t.isActive} /></td>
              {canEdit && (
                <td className="hidden px-4 py-2 sm:table-cell">{/* Hidden on phones: the name opens the edit form, which has Switch too. */}<div className="flex justify-end gap-1">
                  <Button size="sm" variant="ghost" aria-label={`Edit ${t.name}`} onClick={() => startEdit(t.code)}><Pencil /> Edit</Button>
                  <Button size="sm" variant="ghost" disabled={update.isPending}
                    onClick={() => update.mutate({ code: t.code, isActive: t.isActive === false }, { onSuccess: () => setMsg({ tone: 'good', text: `${t.name} switched ${t.isActive === false ? 'on' : 'off'}.` }), onError: fail })}>
                    {t.isActive === false ? 'Switch on' : 'Switch off'}
                  </Button>
                </div></td>
              )}
            </tr>
          ))}
        </Table>
        )}</Paged>
      )}
    </>
  )
}
