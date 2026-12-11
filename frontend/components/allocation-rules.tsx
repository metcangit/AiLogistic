'use client'

import { Paged } from '@/components/list-toolbar'
import { useState, type FormEvent } from 'react'
import { Pencil, Plus } from 'lucide-react'
import { Dialog, Note, problem, selectClass } from '@/components/bookings/parts'
import { LoadingRows, QueryError } from '@/components/query-state'
import { StatusBadge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Field } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { SwitchField } from '@/components/ui/switch-field'
import { useCustomers, useVehicleTypes } from '@/hooks/use-bookings'
import { useBranches } from '@/hooks/use-locations'
import {
  useAllocationRules, useDeactivateAllocationRule, useSaveAllocationRule,
  type AllocationRule, type AllocationRuleInput, type AllocationStrategy,
} from '@/hooks/use-allocation-rules'

export const STRATEGY_LABEL: Record<AllocationStrategy, string> = {
  MANUAL: 'Dispatcher approves',
  FIRST_ACCEPT: 'First carrier to accept wins',
  LOWEST_RATE: 'Lowest rate wins when offers close',
}

type Draft = AllocationRuleInput & { code?: string }
const blank: Draft = { name: '', strategy: 'MANUAL', isActive: true, isDefault: false, requireRemarksOnOverride: false, fallbackToNextRanked: false }

/** Allocation rules: which way a request's carrier is picked. The most specific active rule that fits a new request wins;
 * the default rule covers everything else. Only admins manage them. */
export function AllocationRulesCard() {
  const rules = useAllocationRules(true)
  const branches = useBranches()
  const types = useVehicleTypes()
  const customers = useCustomers()
  const save = useSaveAllocationRule()
  const deactivate = useDeactivateAllocationRule()
  const [draft, setDraft] = useState<Draft | null>(null)
  const [notice, setNotice] = useState('')
  const name = (items: { code: string; name?: string | null }[] | undefined, code?: string | null) => items?.find((x) => x.code === code)?.name ?? code
  const scoped = !!(draft && (draft.originBranchCode || draft.destinationBranchCode || draft.vehicleTypeCode || draft.customerCode))
  const busy = save.isPending || deactivate.isPending

  function scopeText(r: AllocationRule) {
    const parts = [
      r.originBranchCode && `from ${name(branches.data, r.originBranchCode)}`,
      r.destinationBranchCode && `to ${name(branches.data, r.destinationBranchCode)}`,
      r.vehicleTypeCode && name(types.data, r.vehicleTypeCode),
      r.customerCode && `customer ${name(customers.data, r.customerCode)}`,
    ].filter(Boolean)
    return parts.length ? parts.join(' · ') : r.isDefault ? 'Every other request' : 'Not used until limited to a branch, vehicle type or customer, or made the default'
  }
  function terms(r: AllocationRuleInput) {
    return [
      r.rateCeilingPercent && `rate up to ${Number(r.rateCeilingPercent)}% of base`,
      (r.minAcceptedBids ?? 1) > 1 && `waits for ${r.minAcceptedBids} accepted offers`,
      r.fallbackToNextRanked && 'next-ranked carrier if vehicle details are late',
      r.requireRemarksOnOverride && 'reason needed to skip rank 1',
    ].filter(Boolean).join(' · ')
  }
  function open(d: Draft) { save.reset(); deactivate.reset(); setNotice(''); setDraft(d) }
  function submit(e: FormEvent) {
    e.preventDefault()
    if (!draft || busy || !draft.name.trim()) return
    save.mutate({ ...draft, name: draft.name.trim(), isDefault: scoped ? false : draft.isDefault }, {
      onSuccess: () => { setNotice(draft.code ? 'Allocation rule saved.' : 'Allocation rule added.'); setDraft(null) },
    })
  }
  const pick = (label: string, id: keyof Draft, items: { code: string; name?: string | null }[] | undefined, any: string) => draft && (
    <Field id={`ar-${id}`} label={label}>
      <select id={`ar-${id}`} className={selectClass} value={(draft[id] as string | null | undefined) ?? ''}
        onChange={(e) => setDraft({ ...draft, [id]: e.target.value || null })}>
        <option value="">{any}</option>
        {(items ?? []).map((x) => <option key={x.code} value={x.code}>{x.name ?? x.code}</option>)}
      </select>
    </Field>
  )

  return (
    <Card>
      <CardHeader>
        <CardTitle>Allocation rules</CardTitle>
        <CardDescription>How the carrier for a new request is picked. A rule for a branch, vehicle type or customer wins over the default rule. A request keeps the rule it started with.</CardDescription>
      </CardHeader>
      <CardContent className="grid gap-3">
        {notice && <Note tone="good">{notice}</Note>}
        {deactivate.isError && <Note tone="error">{problem(deactivate.error)}</Note>}
        {rules.isPending ? <LoadingRows /> : rules.isError ? <QueryError error={rules.error} what="load allocation rules" /> : (
          <Paged rows={[...rules.data].sort((a, b) => Number(!!b.isDefault) - Number(!!a.isDefault) || Number(b.isActive !== false) - Number(a.isActive !== false))} size={10} hideSingle noun="rules">{(pageRows) => (
          <ul className="divide-y rounded-md border">
            {rules.data.length === 0 && <li className="p-3 text-sm text-muted-foreground">No allocation rules yet.</li>}
            {pageRows.map((r) => (
                <li key={r.code} className="flex flex-wrap items-start justify-between gap-3 p-3 text-sm">
                  <div className="min-w-0">
                    <div className="flex flex-wrap items-center gap-2">
                      <span className="font-medium">{r.name}</span>
                      {r.isDefault && <span className="rounded-full border px-2 py-0.5 text-[11px] text-muted-foreground">Default</span>}
                      <StatusBadge active={r.isActive} />
                    </div>
                    <div className="text-muted-foreground">{STRATEGY_LABEL[r.strategy] ?? r.strategy} · {scopeText(r)}</div>
                    {terms(r) && <div className="text-xs text-muted-foreground">{terms(r)}</div>}
                  </div>
                  <div className="flex gap-2">
                    <Button type="button" size="sm" variant="outline" aria-label={`Edit ${r.name}`} disabled={busy} onClick={() => open({ ...r })}><Pencil /> Edit</Button>
                    {r.isActive !== false && !r.isDefault && (
                      <Button type="button" size="sm" variant="ghost" aria-label={`Switch off ${r.name}`} disabled={busy}
                        onClick={() => { setNotice(''); deactivate.mutate(r.code, { onSuccess: () => setNotice(`${r.name} switched off.`) }) }}>Switch off</Button>
                    )}
                  </div>
                </li>
              ))}
          </ul>
          )}</Paged>
        )}
        <Button type="button" variant="outline" className="w-fit" disabled={busy} onClick={() => open({ ...blank })}><Plus /> Add rule</Button>
      </CardContent>

      {draft && (
        <Dialog title={draft.code ? 'Edit allocation rule' : 'Add allocation rule'} onClose={() => { if (!save.isPending) setDraft(null) }}>
          <form onSubmit={submit} className="grid gap-3">
            <Field id="ar-name" label="Name">
              <Input id="ar-name" value={draft.name} maxLength={100} required autoFocus onChange={(e) => setDraft({ ...draft, name: e.target.value })} />
            </Field>
            <Field id="ar-strategy" label="How the carrier is picked">
              <select id="ar-strategy" className={selectClass} value={draft.strategy}
                onChange={(e) => setDraft({ ...draft, strategy: e.target.value as AllocationStrategy })}>
                {(Object.keys(STRATEGY_LABEL) as AllocationStrategy[]).map((s) => <option key={s} value={s}>{STRATEGY_LABEL[s]}</option>)}
              </select>
            </Field>
            <fieldset className="grid gap-3 rounded-md border p-3 sm:grid-cols-2">
              <legend className="px-1 text-sm font-medium">Use for (leave empty for any)</legend>
              {pick('Origin branch', 'originBranchCode', branches.data, 'Any origin')}
              {pick('Destination branch', 'destinationBranchCode', branches.data, 'Any destination')}
              {pick('Vehicle type', 'vehicleTypeCode', types.data, 'Any vehicle type')}
              {pick('Customer', 'customerCode', customers.data, 'Any customer')}
            </fieldset>
            <div className="grid gap-3 sm:grid-cols-3">
              <Field id="ar-ceiling" label="Highest rate (% of base)" hint="Empty: no limit">
                <Input id="ar-ceiling" inputMode="decimal" value={draft.rateCeilingPercent ?? ''} placeholder="e.g. 110"
                  onChange={(e) => setDraft({ ...draft, rateCeilingPercent: e.target.value.trim() || null })} />
              </Field>
              <Field id="ar-min" label="Accepted offers to wait for" hint="Empty: 1">
                <Input id="ar-min" type="number" min="1" value={draft.minAcceptedBids ?? ''}
                  onChange={(e) => setDraft({ ...draft, minAcceptedBids: e.target.value ? e.target.valueAsNumber : null })} />
              </Field>
              <Field id="ar-priority" label="Order among matching rules" hint="1 is tried first">
                <Input id="ar-priority" type="number" min="1" value={draft.priority ?? ''}
                  onChange={(e) => setDraft({ ...draft, priority: e.target.value ? e.target.valueAsNumber : null })} />
              </Field>
            </div>
            <SwitchField id="ar-fallback" label="Give it to the next-ranked carrier if vehicle details are late"
              checked={!!draft.fallbackToNextRanked} onChange={(e) => setDraft({ ...draft, fallbackToNextRanked: e.target.checked })} />
            <SwitchField id="ar-remarks" label="Ask for a reason when the dispatcher skips the rank 1 carrier"
              checked={!!draft.requireRemarksOnOverride} onChange={(e) => setDraft({ ...draft, requireRemarksOnOverride: e.target.checked })} />
            <SwitchField id="ar-default" label="Default rule" hint={scoped ? 'A rule limited to a branch, vehicle type or customer cannot be the default.' : 'Used when no other rule fits.'}
              disabled={scoped} checked={!scoped && !!draft.isDefault} onChange={(e) => setDraft({ ...draft, isDefault: e.target.checked })} />
            <SwitchField id="ar-active" label="Active" checked={draft.isActive !== false} onChange={(e) => setDraft({ ...draft, isActive: e.target.checked })} />
            {save.isError && <Note tone="error">{problem(save.error)}</Note>}
            <div className="flex gap-2">
              <Button disabled={save.isPending || !draft.name.trim()}>{save.isPending ? 'Saving…' : draft.code ? 'Save rule' : 'Add rule'}</Button>
              <Button type="button" variant="outline" disabled={save.isPending} onClick={() => setDraft(null)}>Cancel</Button>
            </div>
          </form>
        </Dialog>
      )}
    </Card>
  )
}
