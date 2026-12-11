'use client'

import { offerWords } from '@/lib/wording'
import { useState } from 'react'
import { Plus } from 'lucide-react'
import { useAuth } from '@/lib/auth'
import { can } from '@/lib/permissions'
import { useVehicleTypes } from '@/hooks/use-bookings'
import { useCarriers, useVehicles } from '@/hooks/use-fleet'
import { useBranches } from '@/hooks/use-locations'
import { useAddPriority, useCriteria, usePriorities, useUpdateCriteria, useUpdatePriority, type BidPriority, type NewPriority } from '@/hooks/use-priorities'
import { ImportButton } from '@/components/import-button'
import { priorityImport } from '@/lib/import-specs'
import { NoAccess, PageHeader } from '@/components/app-shell'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Card, CardContent } from '@/components/ui/card'
import { Field } from '@/components/ui/field'
import { LoadingRows, QueryError } from '@/components/query-state'
import { Dialog, Note, problem, selectClass } from '@/components/bookings/parts'
import { choosableTypes } from '@/lib/vehicle'
import { Paged } from '@/components/list-toolbar'

const empty = { originBranchCode: '', destinationBranchCode: '', vehicleTypeCode: '', carrierCode: '', priority: '1' }
const validPriority = (value: number) => Number.isInteger(value) && value >= 1 && value <= 99

type PriorityDialog =
  | { action: 'edit'; item: BidPriority; value: string }
  | { action: 'remove'; item: BidPriority }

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
  const [showInactive, setShowInactive] = useState(false)
  const [dialog, setDialog] = useState<PriorityDialog | null>(null)
  const [msg, setMsg] = useState<{ tone: 'good' | 'error'; text: string } | null>(null)
  const fail = (e: unknown) => setMsg({ tone: 'error', text: problem(e) })

  if (!can(user?.role, 'bid_priorities:read')) return <><PageHeader title="Carrier priorities" /><NoAccess what="view carrier priorities" /></>

  const name = (list: { code: string; name?: string | null }[] | undefined, code: string) => list?.find((x) => x.code === code)?.name ?? code
  const hasInactive = priorities.data?.some((item) => item.isActive !== true)
  // The API sorts by lane then priority, so grouping keeps that order.
  const lanes = new Map<string, BidPriority[]>()
  for (const p of priorities.data ?? []) {
    if (p.isActive !== true && !showInactive) continue
    const key = `${p.originBranchCode}|${p.destinationBranchCode}|${p.vehicleTypeCode}`
    lanes.set(key, [...(lanes.get(key) ?? []), p])
  }
  // Why a carrier on a lane would not get the bid (allocation skips it without saying so).
  const blocked = (p: Pick<NewPriority, 'carrierCode' | 'originBranchCode' | 'vehicleTypeCode'>): string | null => {
    const c = carriers.data?.find((x) => x.code === p.carrierCode)
    if (!c) return null
    if (c.isActive !== true) return 'Carrier is switched off'
    if (p.vehicleTypeCode && c.vehicleTypeCodes.length > 0 && !c.vehicleTypeCodes.includes(p.vehicleTypeCode)) return `${name(types.data, p.vehicleTypeCode)} is not in the carrier’s vehicle types`
    if (p.originBranchCode && c.branchCodes.length > 0 && !c.branchCodes.includes(p.originBranchCode)) return `Carrier does not serve ${name(branches.data, p.originBranchCode)}`
    if (p.vehicleTypeCode && vehicles.data && !vehicles.data.some((v) => v.carrierCode === c.code && v.vehicleTypeCode === p.vehicleTypeCode && v.isActive === true)) return `No active ${name(types.data, p.vehicleTypeCode)}`
    return null
  }
  const carrierError = blocked(form) ?? undefined
  const destinationError = form.originBranchCode && form.originBranchCode === form.destinationBranchCode
    ? 'Choose a destination different from the origin.' : undefined
  const priority = Number(form.priority)
  const complete = form.originBranchCode && form.destinationBranchCode && form.vehicleTypeCode && form.carrierCode &&
    validPriority(priority) && !carrierError && !destinationError
  const select = (field: keyof typeof empty, label: string, choose: string, list: { code: string; name?: string | null }[] | undefined, error?: string) => (
    <Field id={`add-${field}`} label={label} error={error}>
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
    add.mutate({ ...form, priority }, { onSuccess: () => { setForm({ ...form, carrierCode: '' }); setMsg({ tone: 'good', text: 'Priority added.' }) }, onError: fail })
  }

  function openDialog(next: PriorityDialog) {
    update.reset()
    setMsg(null)
    setDialog(next)
  }

  function closeDialog() {
    if (!update.isPending) setDialog(null)
  }

  function saveEdit(e: React.FormEvent) {
    e.preventDefault()
    if (dialog?.action !== 'edit' || !validPriority(Number(dialog.value)) || update.isPending) return
    update.mutate({ code: dialog.item.code, priority: Number(dialog.value) }, {
      onSuccess: () => {
        setDialog(null)
        setMsg({ tone: 'good', text: 'Priority updated.' })
      },
    })
  }

  function removePriority() {
    if (dialog?.action !== 'remove' || update.isPending) return
    update.mutate({ code: dialog.item.code, isActive: false }, {
      onSuccess: () => {
        setDialog(null)
        setMsg({ tone: 'good', text: 'Priority removed from the lane’s active priorities.' })
      },
    })
  }

  function restorePriority(p: BidPriority) {
    setMsg(null)
    update.mutate({ code: p.code, isActive: true }, {
      onSuccess: () => setMsg({ tone: 'good', text: 'Priority restored.' }),
      onError: fail,
    })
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
            {select('destinationBranchCode', 'Destination branch', 'Choose a branch', branches.data, destinationError)}
            {select('vehicleTypeCode', 'Vehicle type', 'Choose a type', choosableTypes(types.data))}
            {select('carrierCode', 'Carrier', 'Choose a carrier', carriers.data, carrierError)}
            <Field id="add-priority" label="Priority" hint="1 is asked first."
              error={form.priority && !validPriority(priority) ? 'Priority must be a whole number between 1 and 99.' : undefined}>
              <Input type="number" min="1" max="99" step="1" value={form.priority} onChange={(e) => setForm({ ...form, priority: e.target.value })} />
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
          {hasInactive && (
            <label className="flex w-fit items-center gap-2 text-sm text-muted-foreground">
              <input type="checkbox" className="size-4 accent-[var(--primary)]" checked={showInactive}
                onChange={(e) => setShowInactive(e.target.checked)} />
              Show inactive priorities
            </label>
          )}
          {priorities.isPending ? <LoadingRows /> : priorities.isError ? <QueryError error={priorities.error} what="view carrier priorities" /> : lanes.size === 0 ? (
            <div className="rounded-lg border border-dashed bg-card p-10 text-center text-sm text-muted-foreground">No active priorities. Lanes without priorities can send offers to any eligible carrier.</div>
          ) : (
            <Paged rows={[...lanes]} resetKey={showInactive} noun="lanes">{(pageLanes) => pageLanes.map(([key, rows]) => (
              <Card key={key}><CardContent className="grid gap-2">
                <h2 className="text-sm font-semibold">{name(branches.data, rows[0].originBranchCode)} → {name(branches.data, rows[0].destinationBranchCode)}<span className="ml-2 font-normal text-muted-foreground">{name(types.data, rows[0].vehicleTypeCode)}</span></h2>
                <ul className="divide-y">
                  {rows.map((p) => {
                    const carrierName = name(carriers.data, p.carrierCode)
                    const active = p.isActive === true
                    const warning = active ? blocked(p) : null
                    return (
                      <li key={p.code} className="flex flex-wrap items-center justify-between gap-2 py-2 text-sm">
                        <div className="flex items-center gap-3">
                          <span className="min-w-6 font-semibold tabular-nums">{p.priority}</span>
                          <div>
                            {carrierName}
                            {warning && <span className="block text-xs text-destructive">Gets no offer: {warning}</span>}
                            {!active && <span className="block text-xs text-muted-foreground">Inactive</span>}
                          </div>
                        </div>
                        {manage && <div className="flex gap-1">
                          {active ? <>
                            <Button size="sm" variant="outline" disabled={update.isPending} aria-label={`Edit priority for ${carrierName}`}
                              onClick={() => openDialog({ action: 'edit', item: p, value: String(p.priority) })}>Edit</Button>
                            <Button size="sm" variant="ghost" className="text-destructive" disabled={update.isPending} aria-label={`Remove priority for ${carrierName}`}
                              onClick={() => openDialog({ action: 'remove', item: p })}>Remove</Button>
                          </> : (
                            <Button size="sm" variant="outline" disabled={update.isPending} aria-label={`Restore priority for ${carrierName}`}
                              onClick={() => restorePriority(p)}>Restore</Button>
                          )}
                        </div>}
                      </li>
                    )
                  })}
                </ul>
              </CardContent></Card>
            ))}</Paged>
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
      {dialog && (
        <Dialog title={dialog.action === 'edit' ? 'Edit priority' : 'Remove priority'} onClose={closeDialog}>
          <p className="mb-3 text-sm font-medium">{name(carriers.data, dialog.item.carrierCode)}</p>
          <p className="mb-4 text-sm text-muted-foreground">
            {name(branches.data, dialog.item.originBranchCode)} → {name(branches.data, dialog.item.destinationBranchCode)} · {name(types.data, dialog.item.vehicleTypeCode)}
          </p>
          {update.isError && <Note tone="error">{problem(update.error)}</Note>}
          {dialog.action === 'edit' ? (
            <form onSubmit={saveEdit} className="grid gap-4">
              <Field id="edit-priority-number" label="Priority" hint="1 is asked first.">
                <Input autoFocus required type="number" min="1" max="99" step="1" value={dialog.value}
                  onChange={(e) => setDialog({ ...dialog, value: e.target.value })} />
              </Field>
              <div className="flex gap-2">
                <Button type="submit" disabled={update.isPending || !validPriority(Number(dialog.value)) || Number(dialog.value) === dialog.item.priority}>Save changes</Button>
                <Button type="button" variant="outline" disabled={update.isPending} onClick={closeDialog}>Cancel</Button>
              </div>
            </form>
          ) : (
            <>
              <p className="mb-4 text-sm">Remove this carrier from the lane’s active priority list? You can restore it from inactive priorities.</p>
              <div className="flex gap-2">
                <Button type="button" variant="outline" autoFocus disabled={update.isPending} onClick={closeDialog}>Cancel</Button>
                <Button type="button" variant="destructive" disabled={update.isPending} onClick={removePriority}>Remove priority</Button>
              </div>
            </>
          )}
        </Dialog>
      )}
    </>
  )
}
