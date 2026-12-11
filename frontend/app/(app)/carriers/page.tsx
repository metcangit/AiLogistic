'use client'

import Link from 'next/link'
import { useState } from 'react'
import { Plus } from 'lucide-react'
import { useAuth } from '@/lib/auth'
import { can } from '@/lib/permissions'
import { useCarriers, useCreateCarrier } from '@/hooks/use-fleet'
import { useVehicleTypes } from '@/hooks/use-bookings'
import { useBranches } from '@/hooks/use-locations'
import { ImportButton } from '@/components/import-button'
import { carrierImport } from '@/lib/import-specs'
import { NoAccess, PageHeader } from '@/components/app-shell'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Card, CardContent } from '@/components/ui/card'
import { Field } from '@/components/ui/field'
import { StatusBadge } from '@/components/ui/badge'
import { LoadingRows, QueryError } from '@/components/query-state'
import { CheckList } from '@/components/check-list'
import { Note, problem } from '@/components/bookings/parts'
import { choosableTypes } from '@/lib/vehicle'
import { EditCell, Paged } from '@/components/list-toolbar'

const emptyCarrier = { name: '', contactName: '', contactPhone: '', contactEmail: '', backupEmail: '', vehicleTypeCodes: [] as string[], branchCodes: [] as string[] }

/** Empty fields are left out of the request. */
function filled(f: typeof emptyCarrier) {
  return Object.fromEntries(Object.entries(f).filter(([, v]) => v.length > 0)) as { name: string } & Partial<typeof emptyCarrier>
}

export default function CarriersPage() {
  const { user } = useAuth()
  const carriers = useCarriers()
  const types = useVehicleTypes()
  const create = useCreateCarrier()
  const manage = can(user?.role, 'carriers:create')
  const canUpdate = can(user?.role, 'carriers:update')
  const [adding, setAdding] = useState(false)
  const [form, setForm] = useState(emptyCarrier)
  const branches = useBranches()
  const [msg, setMsg] = useState<{ tone: 'good' | 'error'; text: string } | null>(null)
  if (!can(user?.role, 'carriers:read')) return <><PageHeader title="Carriers" /><NoAccess what="view carriers" /></>

  const set = (patch: Partial<typeof emptyCarrier>) => setForm({ ...form, ...patch })
  const save = (e: React.FormEvent) => {
    e.preventDefault()
    if (!form.name.trim()) return
    create.mutate(filled(form), {
      onSuccess: (c) => { setForm(emptyCarrier); setAdding(false); setMsg({ tone: 'good', text: `${c.name} added. Open it to add vehicles, field executives and a vendor account.` }) },
      onError: (err) => setMsg({ tone: 'error', text: problem(err) }),
    })
  }

  return (
    <>
      <PageHeader
        title="Carriers"
        description="Vendors that receive booking offers, with their vehicles, field executives and sign-in accounts. Carrier priorities decide who is asked first on each lane."
        actions={<>
          {manage && <ImportButton spec={carrierImport(types.data, branches.data)} />}
          {manage && <Button onClick={() => setAdding(!adding)} aria-expanded={adding}><Plus /> Add carrier</Button>}
        </>}
      />
      {msg && <Note tone={msg.tone}>{msg.text}</Note>}
      {adding && (
        <Card className="mb-4"><CardContent>
          <form onSubmit={save} className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
            <Field id="carrier-name" label="Carrier name"><Input value={form.name} onChange={(e) => set({ name: e.target.value })} /></Field>
            <Field id="contact-name" label="Contact name"><Input value={form.contactName} onChange={(e) => set({ contactName: e.target.value })} /></Field>
            <Field id="contact-phone" label="Contact phone"><Input type="tel" value={form.contactPhone} onChange={(e) => set({ contactPhone: e.target.value })} /></Field>
            <Field id="contact-email" label="Email"><Input type="email" value={form.contactEmail} onChange={(e) => set({ contactEmail: e.target.value })} /></Field>
            <Field id="backup-email" label="Backup email"><Input type="email" value={form.backupEmail} onChange={(e) => set({ backupEmail: e.target.value })} /></Field>
            <div className="grid gap-4 sm:col-span-2 sm:grid-cols-2 lg:col-span-3">
              <CheckList label="Vehicle types" options={choosableTypes(types.data)} value={form.vehicleTypeCodes} onChange={(vehicleTypeCodes) => set({ vehicleTypeCodes })} />
              <CheckList label="Branches" options={branches.data ?? []} value={form.branchCodes} onChange={(branchCodes) => set({ branchCodes })} />
              <p className="text-xs text-muted-foreground sm:col-span-2">The carrier only gets offers for the vehicle types it lists and for requests picked up at the branches it lists. Leave a list empty for no limit. When types are listed, adding a vehicle of a new type adds it.</p>
            </div>
            <div className="flex gap-2 sm:col-span-2 lg:col-span-3">
              <Button type="submit" disabled={!form.name.trim() || create.isPending}>Save carrier</Button>
              <Button type="button" variant="outline" onClick={() => setAdding(false)}>Close</Button>
            </div>
          </form>
        </CardContent></Card>
      )}
      {carriers.isPending ? <LoadingRows /> : carriers.isError ? <QueryError error={carriers.error} what="view carriers" /> : (
        <Paged rows={carriers.data} noun="carriers">{(pageRows) => (
        <div className="overflow-x-auto rounded-lg border bg-card">
          <table className="w-full text-sm">
            <thead className="border-b bg-muted/50 text-xs text-muted-foreground"><tr><th className="px-4 py-2.5 text-left font-medium">Carrier</th><th className="hidden px-4 py-2.5 text-left font-medium sm:table-cell">Contact</th><th className="px-4 py-2.5 text-left font-medium">Status</th>{canUpdate && <th className="hidden w-px sm:table-cell" />}</tr></thead>
            <tbody className="divide-y">
              {carriers.data.length === 0 && <tr><td colSpan={canUpdate ? 4 : 3} className="px-4 py-10 text-center text-muted-foreground">No carriers yet. Add the first one to start sending offers.</td></tr>}
              {pageRows.map((c) => (
                <tr key={c.code} className="hover:bg-muted/40">
                  <td className="px-4 py-3"><Link href={`/carriers/${c.code}`} className="font-medium hover:text-primary hover:underline">{c.name}</Link><div className="font-mono text-xs text-muted-foreground">{c.code}</div>
                    {/* On phones the contact sits under the name instead of in its own column. */}
                    {c.contactName && <div className="text-xs text-muted-foreground sm:hidden">{c.contactName}{c.contactPhone && <span className="whitespace-nowrap"> · {c.contactPhone}</span>}</div>}</td>
                  <td className="hidden px-4 py-3 sm:table-cell">{c.contactName ?? '-'}{c.contactPhone && <div className="whitespace-nowrap text-xs text-muted-foreground">{c.contactPhone}</div>}</td>
                  <td className="px-4 py-3"><StatusBadge active={c.isActive} /></td>
                  {canUpdate && <EditCell href={`/carriers/${c.code}`} name={c.name ?? c.code} />}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
        )}</Paged>
      )}
    </>
  )
}
