'use client'

import { useState } from 'react'
import { useAuth } from '@/lib/auth'
import { can } from '@/lib/permissions'
import { useVehicleTypes } from '@/hooks/use-bookings'
import { useCarriers, useVehicles } from '@/hooks/use-fleet'
import { useBranches } from '@/hooks/use-locations'
import { useAddPriority, useCriteria, usePriorities, useUpdateCriteria, useUpdatePriority, type BidPriority } from '@/hooks/use-priorities'
import { NoAccess, PageHeader } from '@/components/app-shell'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Card, CardContent } from '@/components/ui/card'
import { LoadingRows, QueryError } from '@/components/query-state'
import { Note, problem, selectClass } from '@/components/bookings/parts'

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
  const [form, setForm] = useState(empty)
  const [msg, setMsg] = useState<{ tone: 'good' | 'error'; text: string } | null>(null)
  const fail = (e: unknown) => setMsg({ tone: 'error', text: problem(e) })

  if (!can(user?.role, 'bid_priorities:read')) return <><PageHeader title="Bid priorities" /><NoAccess what="view bid priorities" /></>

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
  const select = (field: keyof typeof empty, label: string, list: { code: string; name?: string | null }[] | undefined) => (
    <select className={selectClass} aria-label={label} value={form[field]} onChange={(e) => setForm({ ...form, [field]: e.target.value })}>
      <option value="">{label}</option>
      {list?.map((x) => <option key={x.code} value={x.code}>{x.name || x.code}</option>)}
    </select>
  )

  return (
    <>
      <PageHeader title="Bid priorities" description="Who gets bids first on each lane. Carriers with the same number are asked together. When all of them expire or decline, the next number is asked." />
      {msg && <Note tone={msg.tone}>{msg.text}</Note>}
      <div className="grid gap-6 lg:grid-cols-[1fr_300px]">
        <div className="grid h-fit gap-3">
          {priorities.isPending ? <LoadingRows /> : priorities.isError ? <QueryError error={priorities.error} what="view bid priorities" /> : lanes.size === 0 ? (
            <div className="rounded-lg border border-dashed bg-card p-10 text-center text-sm text-muted-foreground">No priorities yet. Until a lane has one, every carrier with the vehicle type gets a bid.</div>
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
                          {p.isActive !== false && blocked(p) && <span className="block text-xs text-destructive">Gets no bid: {blocked(p)}</span>}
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
          {manage && (
            <Card><CardContent className="grid gap-3">
              <h2 className="text-sm font-semibold">Add priority</h2>
              {select('originBranchCode', 'Origin branch', branches.data)}
              {select('destinationBranchCode', 'Destination branch', branches.data)}
              {select('vehicleTypeCode', 'Vehicle type', types.data)}
              {select('carrierCode', 'Carrier', carriers.data)}
              <Input type="number" min="1" max="99" aria-label="Priority" placeholder="Priority" value={form.priority} onChange={(e) => setForm({ ...form, priority: e.target.value })} />
              <Button disabled={!complete || add.isPending}
                onClick={() => add.mutate({ ...form, priority: Number(form.priority) }, { onSuccess: () => { setForm({ ...form, carrierCode: '' }); setMsg({ tone: 'good', text: 'Priority added.' }) }, onError: fail })}>
                Add priority
              </Button>
            </CardContent></Card>
          )}
          <Card><CardContent className="grid gap-3">
            <h2 className="text-sm font-semibold">Allocation criteria</h2>
            {criteria.data?.map((c) => (
              <label key={c.code} className="flex items-start gap-2 text-sm">
                <input type="checkbox" className="mt-0.5 size-4 accent-[var(--primary)]" disabled={!manage || updateCriteria.isPending} checked={c.isActive !== false}
                  onChange={(e) => updateCriteria.mutate({ code: c.code, isActive: e.target.checked }, { onError: fail })} />
                <span>{c.name || c.criteriaType}{c.description && <span className="block text-xs text-muted-foreground">{c.description}</span>}</span>
              </label>
            ))}
          </CardContent></Card>
        </div>
      </div>
    </>
  )
}
