'use client'

import Link from 'next/link'
import { useState } from 'react'
import { useAuth } from '@/lib/auth'
import { can } from '@/lib/permissions'
import { useCarriers, useCreateCarrier, useCreateVehicleType } from '@/hooks/use-fleet'
import { useVehicleTypes } from '@/hooks/use-bookings'
import { useBranches } from '@/hooks/use-locations'
import { NoAccess, PageHeader } from '@/components/app-shell'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Card, CardContent } from '@/components/ui/card'
import { StatusBadge } from '@/components/ui/badge'
import { LoadingRows, QueryError } from '@/components/query-state'
import { Note, problem } from '@/components/bookings/parts'

const emptyCarrier = { name: '', contactName: '', contactPhone: '', contactEmail: '', backupEmail: '', vehicleTypeCodes: [] as string[], branchCodes: [] as string[] }

/** Empty fields are left out of the request. */
function filled(f: typeof emptyCarrier) {
  return Object.fromEntries(Object.entries(f).filter(([, v]) => v.length > 0)) as { name: string } & Partial<typeof emptyCarrier>
}

function CheckList({ label, options, value, onChange }: { label: string; options: { code: string; name?: string | null }[]; value: string[]; onChange: (v: string[]) => void }) {
  return (
    <fieldset className="grid gap-1">
      <legend className="mb-1 text-xs text-muted-foreground">{label}</legend>
      <div className="grid max-h-32 gap-1 overflow-y-auto rounded-md border p-2">
        {options.length === 0 && <span className="text-xs text-muted-foreground">None yet</span>}
        {options.map((o) => (
          <label key={o.code} className="flex items-center gap-2 text-sm">
            <input type="checkbox" className="size-4 accent-[var(--primary)]" checked={value.includes(o.code)}
              onChange={(e) => onChange(e.target.checked ? [...value, o.code] : value.filter((c) => c !== o.code))} />
            {o.name || o.code}
          </label>
        ))}
      </div>
    </fieldset>
  )
}

export default function CarriersPage() {
  const { user } = useAuth()
  const carriers = useCarriers()
  const types = useVehicleTypes()
  const create = useCreateCarrier()
  const createType = useCreateVehicleType()
  const manage = can(user?.role, 'carriers:create')
  const [form, setForm] = useState(emptyCarrier)
  const branches = useBranches()
  const [typeName, setTypeName] = useState('')
  const [msg, setMsg] = useState<{ tone: 'good' | 'error'; text: string } | null>(null)
  if (!can(user?.role, 'carriers:read')) return <><PageHeader title="Carriers" /><NoAccess what="view carriers" /></>

  return (
    <>
      <PageHeader title="Carriers" description="Vendors that receive booking bids, with their vehicles, field executives and sign-in accounts. Bid priorities decide who is asked first on each lane." />
      {msg && <Note tone={msg.tone}>{msg.text}</Note>}
      <div className="grid gap-6 lg:grid-cols-[1fr_300px]">
        <div className="grid h-fit gap-3">
          {carriers.isPending ? <LoadingRows /> : carriers.isError ? <QueryError error={carriers.error} what="view carriers" /> : (
            <div className="overflow-x-auto rounded-lg border bg-card">
              <table className="w-full text-sm">
                <thead className="border-b bg-muted/50 text-xs text-muted-foreground"><tr><th className="px-4 py-2.5 text-left font-medium">Carrier</th><th className="hidden px-4 py-2.5 text-left font-medium sm:table-cell">Contact</th><th className="px-4 py-2.5 text-left font-medium">Status</th></tr></thead>
                <tbody className="divide-y">
                  {carriers.data.length === 0 && <tr><td colSpan={3} className="px-4 py-10 text-center text-muted-foreground">No carriers yet. Add the first one to start sending bids.</td></tr>}
                  {carriers.data.map((c) => (
                    <tr key={c.code} className="hover:bg-muted/40">
                      <td className="px-4 py-3"><Link href={`/carriers/${c.code}`} className="font-medium hover:text-primary hover:underline">{c.name}</Link><div className="font-mono text-xs text-muted-foreground">{c.code}</div>
                        {/* On phones the contact sits under the name instead of in its own column. */}
                        {c.contactName && <div className="text-xs text-muted-foreground sm:hidden">{c.contactName}{c.contactPhone && <span className="whitespace-nowrap"> · {c.contactPhone}</span>}</div>}</td>
                      <td className="hidden px-4 py-3 sm:table-cell">{c.contactName ?? '-'}{c.contactPhone && <div className="whitespace-nowrap text-xs text-muted-foreground">{c.contactPhone}</div>}</td>
                      <td className="px-4 py-3"><StatusBadge active={c.isActive} /></td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </div>
        <div className="grid h-fit gap-4">
          {manage && (
            <Card><CardContent className="grid gap-3">
              <h2 className="text-sm font-semibold">Add carrier</h2>
              <Input placeholder="Carrier name" aria-label="Carrier name" value={form.name} onChange={(e) => setForm({ ...form, name: e.target.value })} />
              <Input placeholder="Contact name" aria-label="Contact name" value={form.contactName} onChange={(e) => setForm({ ...form, contactName: e.target.value })} />
              <Input type="tel" placeholder="Contact phone" aria-label="Contact phone" value={form.contactPhone} onChange={(e) => setForm({ ...form, contactPhone: e.target.value })} />
              <Input type="email" placeholder="Email" aria-label="Email" value={form.contactEmail} onChange={(e) => setForm({ ...form, contactEmail: e.target.value })} />
              <Input type="email" placeholder="Backup email" aria-label="Backup email" value={form.backupEmail} onChange={(e) => setForm({ ...form, backupEmail: e.target.value })} />
              <CheckList label="Vehicle types" options={types.data ?? []} value={form.vehicleTypeCodes} onChange={(vehicleTypeCodes) => setForm({ ...form, vehicleTypeCodes })} />
              <CheckList label="Branches" options={branches.data ?? []} value={form.branchCodes} onChange={(branchCodes) => setForm({ ...form, branchCodes })} />
              <Button disabled={!form.name.trim() || create.isPending}
                onClick={() => create.mutate(filled(form), { onSuccess: (c) => { setForm(emptyCarrier); setMsg({ tone: 'good', text: `${c.name} added. Open it to add vehicles, field executives and a vendor account.` }) }, onError: (e) => setMsg({ tone: 'error', text: problem(e) }) })}>Add carrier</Button>
            </CardContent></Card>
          )}
          <Card><CardContent className="grid gap-3">
            <h2 className="text-sm font-semibold">Vehicle types</h2>
            <ul className="grid gap-1 text-sm">{types.data?.map((t) => <li key={t.code} className="flex justify-between gap-2"><span>{t.name}</span><span className="font-mono text-xs text-muted-foreground">{t.code}</span></li>)}</ul>
            {manage && (
              <div className="flex gap-2">
                <Input placeholder="New type, e.g. Truck 24 ft" aria-label="New vehicle type" value={typeName} onChange={(e) => setTypeName(e.target.value)} />
                <Button variant="outline" disabled={!typeName.trim() || createType.isPending} onClick={() => createType.mutate({ name: typeName }, { onSuccess: () => setTypeName(''), onError: (e) => setMsg({ tone: 'error', text: problem(e) }) })}>Add</Button>
              </div>
            )}
          </CardContent></Card>
        </div>
      </div>
    </>
  )
}
