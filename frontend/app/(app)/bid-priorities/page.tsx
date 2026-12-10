'use client'

import { offerWords } from '@/lib/wording'
import { useState } from 'react'
import { Plus } from 'lucide-react'
import { useAuth } from '@/lib/auth'
import { can } from '@/lib/permissions'
import { useVehicleTypes } from '@/hooks/use-bookings'
import { useCarriers, useVehicles } from '@/hooks/use-fleet'
import { useBranches } from '@/hooks/use-locations'
import { useAddPriority, useCriteria, usePriorities, useUpdateCriteria, useUpdatePriority, type BidPriority } from '@/hooks/use-priorities'
import { ImportButton } from '@/components/import-button'
import { priorityImport } from '@/lib/import-specs'
import { NoAccess, PageHeader } from '@/components/app-shell'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Card, CardContent } from '@/components/ui/card'
import { Field } from '@/components/ui/field'
import { LoadingRows, QueryError } from '@/components/query-state'
import { Note, problem, selectClass } from '@/components/bookings/parts'
import { choosableTypes } from '@/lib/vehicle'

const empty = { originBranchCode: '', destinationBranchCode: '', vehicleTypeCode: '', carrierCode: '', priority: '1' }

export default function BidPrioritiesPage() {
  const { user } = useAuth()
  const manage = can(user?.role, 'bid_priorities:manage')
  const priorities = usePriorities()
  const criteria = useCriteria()
  const branches = useBranches()
  const types = useVehicleTypes()
  const carriers = useCarriers()
  const vehicles = useVehicles()
  const add = useAddPriority()
  const update = useUpdatePriority()
  const updateCriteria = useUpdateCriteria()
  const [adding, setAdding] = useState(false)
  const [form, setForm] = useState(empty)
  const [msg, setMsg] = useState<{ tone: 'good' | 'error'; text: string } | null>(null)
  const fail = (e: unknown) => setMsg({ tone: 'error', text: problem(e) })

  if (!can(user?.role, 'bid_priorities:read')) return <><PageHeader title="Carrier priorities" /><NoAccess what="view carrier priorities" /></>

  const name = (list: { code: string; name?: string | null }[] | undefined, code: string) => list?.find((x) => x.code === code)?.name ?? code
  // The API sorts by lane then priority, so grouping keeps that order.
  const lanes = new Map<string, BidPriority[]>()
  for (const p of priorities.data ?? []) {
    const key = `${p.originBranchCode}|${p.destinationBranchCode}|${p.vehicleTypeCode}`
    lanes.set(key, [...(lanes.get(key) ?? []), p])
  }
  // Why a carrier on a lane would not get the bid (allocation skips it without saying so).
  const blocked = (p: BidPriority): string | null => {
    const c = carriers.data?.find((x) => x.code === p.carrierCode)
    if (!c || !vehicles.data) return null
    if (c.isActive === false) return 'Carrier is switched off'
    if (c.vehicleTypeCodes.length > 0 && !c.vehicleTypeCodes.includes(p.vehicleTypeCode)) return `${name(types.data, p.vehicleTypeCode)} is not in the carrier’s vehicle types`
    if (c.branchCodes.length > 0 && !c.branchCodes.includes(p.originBranchCode)) return `Carrier does not serve ${name(branches.data, p.originBranchCode)}`
    if (!vehicles.data.some((v) => v.carrierCode === c.code && v.vehicleTypeCode === p.vehicleTypeCode && v.isActive !== false)) return `No active ${name(types.data, p.vehicleTypeCode)}`
    return null
  }
  const complete = form.originBranchCode && form.destinationBranchCode && form.vehicleTypeCode && form.carrierCode && Number(form.priority) >= 1
  const select = (field: keyof typeof empty, label: string, choose: string, list: { code: string; name?: string | null }[] | undefined) => (
    <Field id={`add-${field}`} label={label}>
      <select className={selectClass} value={form[field]} onChange={(e) => setForm({ ...form, [field]: e.target.value })}>
        <option value="">{choose}</option>
        {list?.map((x) => <option key={x.code} value={x.code}>{x.name || x.code}</option>)}
      </select>
    </Field>
  )
  const save = (e: React.FormEvent) => {
    e.preventDefault()
    if (!complete) return
    // The lane stays chosen so several carriers can be added to it in a row.
    add.mutate({ ...form, priority: Number(form.priority) }, { onSuccess: () => { setForm({ ...form, carrierCode: '' }); setMsg({ tone: 'good', text: 'Priority added.' }) }, onError: fail })
  }

  return (
    <>
      <PageHeader
        title="Carrier priorities"
        description="Who gets offers first on each lane. Carriers with the same number are asked together. When all of them expire or decline, the next number is asked."
        actions={<>
          {manage && <ImportButton spec={priorityImport(branches.data, types.data, carriers.data)} />}
          {manage && <Button onClick={() => setAdding(!adding)} aria-expanded={adding}><Plus /> Add priority</Button>}
        </>}
      />
      {msg && <Note tone={msg.tone}>{msg.text}</Note>}
      {adding && (
        <Card className="mb-4"><CardContent>
          <form onSubmit={save} className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
            {select('originBranchCode', 'Origin branch', 'Choose a branch', branches.data)}
            {select('destinationBranchCode', 'Destination branch', 'Choose a branch', branches.data)}
            {select('vehicleTypeCode', 'Vehicle type', 'Choose a type', choosableTypes(types.data))}
            {select('carrierCode', 'Carrier', 'Choose a carrier', carriers.data)}
            <Field id="add-priority" label="Priority" hint="1 is asked first.">
              <Input type="number" min="1" max="99" value={form.priority} onChange={(e) => setForm({ ...form, priority: e.target.value })} />
            </Field>
            <div className="flex items-start gap-2 sm:pt-5">
              <Button type="submit" disabled={!complete || add.isPending}>Save priority</Button>
              <Button type="button" variant="outline" onClick={() => setAdding(false)}>Close</Button>
            </div>
          </form>
        </CardContent></Card>
      )}
      <div className="grid gap-6 lg:grid-cols-[1fr_300px]">
        <div className="grid h-fit gap-3">
          {priorities.isPending ? <LoadingRows /> : priorities.isError ? <QueryError error={priorities.error} what="view carrier priorities" /> : lanes.size === 0 ? (
            <div className="rounded-lg border border-dashed bg-card p-10 text-center text-sm text-muted-foreground">No priorities yet. Until a lane has one, every carrier with the vehicle type gets an offer.</div>
          ) : (
            [...lanes].map(([key, rows]) => (
              <Card key={key}><CardContent className="grid gap-2">
                <h2 className="text-sm font-semibold">{name(branches.data, rows[0].originBranchCode)} → {name(branches.data, rows[0].destinationBranchCode)}<span className="ml-2 font-normal text-muted-foreground">{name(types.data, rows[0].vehicleTypeCode)}</span></h2>
                <ul className="divide-y">
                  {rows.map((p) => (
                    <li key={p.code} className="flex items-center justify-between gap-3 py-2 text-sm">
                      <span className="flex items-center gap-3">
                        {manage ? (
                          <Input type="number" min="1" max="99" className="w-16" aria-label={`Priority of ${name(carriers.data, p.carrierCode)}`} defaultValue={p.priority} key={p.priority}
                            onBlur={(e) => { const priority = Number(e.target.value); if (priority !== p.priority) update.mutate({ code: p.code, priority }, { onError: fail }) }} />
                        ) : <span className="w-8 font-semibold">{p.priority}</span>}
                        <span className={p.isActive === false ? 'text-muted-foreground line-through' : ''}>
                          {name(carriers.data, p.carrierCode)}
                          {p.isActive !== false && blocked(p) && <span className="block text-xs text-destructive">Gets no offer: {blocked(p)}</span>}
                        </span>
                      </span>
                      {manage && (
                        <Button size="sm" variant="ghost" disabled={update.isPending} onClick={() => update.mutate({ code: p.code, isActive: p.isActive === false }, { onError: fail })}>
                          {p.isActive === false ? 'Turn on' : 'Turn off'}
                        </Button>
                      )}
                    </li>
                  ))}
                </ul>
              </CardContent></Card>
            ))
          )}
        </div>
        <div className="grid h-fit gap-4">
          <Card><CardContent className="grid gap-3">
            <h2 className="text-sm font-semibold">Allocation criteria</h2>
            {criteria.data?.map((c) => (
              <label key={c.code} className="flex items-start gap-2 text-sm">
                <input type="checkbox" className="mt-0.5 size-4 accent-[var(--primary)]" disabled={!manage || updateCriteria.isPending} checked={c.isActive !== false}
                  onChange={(e) => updateCriteria.mutate({ code: c.code, isActive: e.target.checked }, { onError: fail })} />
                <span>{offerWords(c.name) || c.criteriaType}{c.description && <span className="block text-xs text-muted-foreground">{offerWords(c.description)}</span>}</span>
              </label>
            ))}
          </CardContent></Card>
        </div>
      </div>
    </>
  )
}
