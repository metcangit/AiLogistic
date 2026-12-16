'use client'

import { useState } from 'react'
import { ArrowDown, ArrowUp, X } from 'lucide-react'
import { Dialog, Note, problem } from '@/components/bookings/parts'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { useAddCriteria, useCriteria, useRemoveCriteria, useUpdateCriteria, type AllocationCriteria } from '@/hooks/use-priorities'
import { SwitchField } from '@/components/ui/switch-field'
import { LoadingRows, QueryError } from '@/components/query-state'

const CAPACITY = 'CAPACITY_ON_DATE'
const hints: Record<string, string> = {
  PRIORITY_ORDER: 'Match the route and vehicle type, then follow carrier tiers in tier-by-tier mode. Switch off to include all eligible carriers in one group.',
  CAPACITY_ON_DATE: 'Skip carriers without a free vehicle of the requested type on the pickup date.',
}
const ONE_AT_A_TIME = ['NEAREST_FIRST', 'FAIR_ROTATION', 'ACCEPT_RATE']

export function AllocationCriteriaCard({ manage, allAtOnce }: { manage: boolean; allAtOnce: boolean }) {
  const criteria = useCriteria()
  const update = useUpdateCriteria()
  const add = useAddCriteria()
  const remove = useRemoveCriteria()
  const [removing, setRemoving] = useState<AllocationCriteria | null>(null)
  const [msg, setMsg] = useState<{ tone: 'good' | 'error'; text: string } | null>(null)
  const busy = update.isPending || add.isPending || remove.isPending
  const list = (criteria.data ?? []).filter(c => c.criteriaType !== 'LANE_MATCH').sort((a, b) => (a.sequence ?? 999) - (b.sequence ?? 999) || a.code.localeCompare(b.code))
  // Older databases have no capacity row until the first time it is enabled.
  if (!list.some(c => c.criteriaType === CAPACITY)) {
    list.push({ code: '', criteriaType: CAPACITY, name: 'Vehicle capacity', isActive: false, description: null, sequence: null })
  }
  const labelFor = (c: AllocationCriteria) => {
    if (c.criteriaType === 'PRIORITY_ORDER') return 'Carrier priority'
    if (c.criteriaType === CAPACITY) return 'Vehicle capacity'
    return c.name ?? c.criteriaType
  }
  const oneAtATime = list.some((c) => c.isActive !== false && ONE_AT_A_TIME.includes(c.criteriaType))
  const fail = (e: unknown) => setMsg({ tone: 'error', text: problem(e) })

  // Swap with the neighbour: both get each other's place in the order.
  async function move(i: number, by: -1 | 1) {
    const a = list[i], b = list[i + by]
    if (!a || !b) return
    setMsg(null)
    try {
      // Preserve the hidden lane row's position in the stored sequence.
      await update.mutateAsync({ code: a.code, sequence: b.sequence ?? i + by + 1 })
      await update.mutateAsync({ code: b.code, sequence: a.sequence ?? i + 1 })
    } catch (e) { fail(e) }
  }

  if (criteria.isPending) return <LoadingRows />
  if (criteria.isError) return <QueryError error={criteria.error} what="load allocation criteria" />

  return (
    <Card><CardContent className="grid gap-3">
      <h2 className="text-sm font-semibold">Allocation criteria</h2>
      {msg && <Note tone={msg.tone}>{msg.text}</Note>}
      <ol className="grid gap-2">
        {list.map((c, i) => (
          <li key={c.criteriaType} className="flex items-center gap-2">
            <SwitchField className="min-w-0 flex-1"
              label={labelFor(c)}
              aria-label={labelFor(c)}
              hint={hints[c.criteriaType] ?? c.description ?? undefined}
              disabled={!manage || busy} checked={c.isActive !== false}
              onChange={(e) => {
                setMsg(null)
                if (!c.code) add.mutate(CAPACITY, { onError: fail })
                else update.mutate({ code: c.code, isActive: e.target.checked }, { onError: fail })
              }} />
            {manage && ONE_AT_A_TIME.includes(c.criteriaType) && (
              <span className="flex shrink-0 flex-col items-end gap-0.5">
                <span className="flex">
                  <Button type="button" size="icon" variant="ghost" className="size-7" disabled={busy || i === 0} aria-label={`Move ${c.name} up`} onClick={() => move(i, -1)}><ArrowUp /></Button>
                  <Button type="button" size="icon" variant="ghost" className="size-7" disabled={busy || !list[i + 1]?.code} aria-label={`Move ${c.name} down`} onClick={() => move(i, 1)}><ArrowDown /></Button>
                </span>
                {c.removable && (
                  <Button type="button" size="sm" variant="ghost" className="h-7 px-2 text-xs text-destructive" disabled={busy} aria-label={`Remove ${c.name}`}
                    onClick={() => { setMsg(null); setRemoving(c) }}><X className="size-3" /> Remove</Button>
                )}
              </span>
            )}
          </li>
        ))}
      </ol>
      {oneAtATime && (
        <p className="rounded-md bg-muted/60 p-2 text-xs text-muted-foreground">
          {allAtOnce
            ? 'Carrier ordering applies in tier-by-tier mode. All at once sends to eligible carriers together.'
            : 'An ordering rule is on, so carriers that share a priority are asked one at a time, best first. The next one is asked when the offer is declined or runs out.'}
        </p>
      )}

      {removing && (
        <Dialog title="Remove allocation criteria" onClose={() => { if (!remove.isPending) setRemoving(null) }}>
          <p className="mb-4 text-sm">Remove “{removing.name}”? New offers stop using it. Adding criteria is currently unavailable.</p>
          {remove.isError && <Note tone="error">{problem(remove.error)}</Note>}
          <div className="flex gap-2">
            <Button type="button" variant="outline" autoFocus disabled={remove.isPending} onClick={() => setRemoving(null)}>Cancel</Button>
            <Button type="button" variant="destructive" disabled={remove.isPending}
              onClick={() => remove.mutate(removing.code, { onSuccess: () => { setMsg({ tone: 'good', text: `${removing.name} removed.` }); setRemoving(null) } })}>Remove</Button>
          </div>
        </Dialog>
      )}
    </CardContent></Card>
  )
}
