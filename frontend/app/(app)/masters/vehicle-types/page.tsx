'use client'

import { useState } from 'react'
import { Plus } from 'lucide-react'
import { useAuth } from '@/lib/auth'
import { can } from '@/lib/permissions'
import { useCreateVehicleType } from '@/hooks/use-fleet'
import { useVehicleTypes } from '@/hooks/use-bookings'
import { PageHeader } from '@/components/app-shell'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Card, CardContent } from '@/components/ui/card'
import { Field } from '@/components/ui/field'
import { StatusBadge } from '@/components/ui/badge'
import { LoadingRows, QueryError } from '@/components/query-state'
import { EmptyRow, Table } from '@/components/list-toolbar'
import { Note, problem } from '@/components/bookings/parts'

export default function VehicleTypesPage() {
  const { user } = useAuth()
  const types = useVehicleTypes()
  const create = useCreateVehicleType()
  const [adding, setAdding] = useState(false)
  const [name, setName] = useState('')
  const [description, setDescription] = useState('')
  const [msg, setMsg] = useState<{ tone: 'good' | 'error'; text: string } | null>(null)

  const save = (e: React.FormEvent) => {
    e.preventDefault()
    if (!name.trim()) return
    create.mutate(
      { name, ...(description.trim() ? { description } : {}) },
      {
        onSuccess: () => { setName(''); setDescription(''); setMsg({ tone: 'good', text: 'Vehicle type added.' }) },
        onError: (err) => setMsg({ tone: 'error', text: problem(err) }),
      },
    )
  }

  return (
    <>
      <PageHeader
        title="Vehicle types"
        description="The kinds of vehicle a booking can ask for."
        actions={can(user?.role, 'vehicle_types:create') && <Button onClick={() => setAdding(!adding)} aria-expanded={adding}><Plus /> Add vehicle type</Button>}
      />
      {msg && <Note tone={msg.tone}>{msg.text}</Note>}
      {adding && (
        <Card className="mb-4"><CardContent>
          <form onSubmit={save} className="grid gap-4 sm:grid-cols-[1fr_2fr_auto] sm:items-end">
            <Field id="name" label="Name"><Input placeholder="Truck 24 ft" value={name} onChange={(e) => setName(e.target.value)} /></Field>
            <Field id="description" label="Description (optional)"><Input value={description} onChange={(e) => setDescription(e.target.value)} /></Field>
            <Button type="submit" disabled={!name.trim() || create.isPending}>Save type</Button>
          </form>
        </CardContent></Card>
      )}
      {types.isPending ? <LoadingRows /> : types.isError ? <QueryError error={types.error} what="view vehicle types" /> : (
        <Table head={['Vehicle type', ['Code', 'hidden sm:table-cell'], 'Status']}>
          {types.data.length === 0 && <EmptyRow cols={3}>No vehicle types yet.</EmptyRow>}
          {types.data.map((t) => (
            <tr key={t.code} className="hover:bg-muted/40">
              <td className="px-4 py-3 font-medium">{t.name}</td>
              <td className="hidden px-4 py-3 font-mono text-xs text-muted-foreground sm:table-cell">{t.code}</td>
              <td className="px-4 py-3"><StatusBadge active={t.isActive} /></td>
            </tr>
          ))}
        </Table>
      )}
    </>
  )
}
