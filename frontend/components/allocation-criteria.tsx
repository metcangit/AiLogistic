'use client'

import { useState } from 'react'
import { ArrowDown, ArrowUp, Plus, X } from 'lucide-react'
import { Dialog, Note, problem } from '@/components/bookings/parts'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { useAddCriteria, useCriteria, useRemoveCriteria, useUpdateCriteria, type AllocationCriteria } from '@/hooks/use-priorities'
import { offerWords } from '@/lib/wording'

/** The criteria an admin can add, with what each does in practice. The API checks the types. */
export const SUGGESTIONS: { type: string; title: string; what: string; example: string; needs: string }[] = [
  {
    type: 'CAPACITY_ON_DATE',
    title: 'Free vehicle on the pickup day',
    what: 'Only carriers that have a free vehicle of the requested type on the pickup day get the offer. Free means the vehicles they entered on the Vehicle capacity page, less bookings already approved for that day.',
    example: 'Sagar has no free Tempo on 12 Dec, so Sagar is skipped and the history says why; Northline is asked instead.',
    needs: 'Carriers keep Vehicle capacity up to date. Without it they are skipped.',
  },
  {
    type: 'NEAREST_FIRST',
    title: 'Nearest carrier first',
    what: 'Within a priority, the carrier based nearest the pickup branch is asked first, then the next nearest.',
    example: 'Pickup in Mumbai: the carrier based in Pune (148 km) is asked before the one in Delhi (1,150 km).',
    needs: 'Branch locations (latitude and longitude) and each vendor account’s home branch. Carriers without one go last.',
  },
  {
    type: 'FAIR_ROTATION',
    title: 'Take turns',
    what: 'Within a priority, the carrier with the fewest offers on this lane in the last 30 days is asked first, so work is shared out.',
    example: 'Northline had the last 3 Mumbai → Pune offers and BlueAxle none, so BlueAxle is asked first next time.',
    needs: 'Nothing extra: it uses the offers already sent.',
  },
  {
    type: 'ACCEPT_RATE',
    title: 'Reliable carriers first',
    what: 'Within a priority, the carrier that accepted the most of its offers in the last 90 days is asked first.',
    example: 'Kaveri accepted 9 of 10 offers and Sagar 2 of 10, so Kaveri is asked first.',
    needs: 'Nothing extra. Carriers with fewer than 3 answered offers count as average, so new carriers get a fair start.',
  },
]
const ONE_AT_A_TIME = ['NEAREST_FIRST', 'FAIR_ROTATION', 'ACCEPT_RATE']

export function AllocationCriteriaCard({ manage, allAtOnce }: { manage: boolean; allAtOnce: boolean }) {
  const criteria = useCriteria()
  const update = useUpdateCriteria()
  const add = useAddCriteria()
  const remove = useRemoveCriteria()
  const [adding, setAdding] = useState(false)
  const [removing, setRemoving] = useState<AllocationCriteria | null>(null)
  const [msg, setMsg] = useState<{ tone: 'good' | 'error'; text: string } | null>(null)
  const busy = update.isPending || add.isPending || remove.isPending
  const list = [...(criteria.data ?? [])].sort((a, b) => (a.sequence ?? 999) - (b.sequence ?? 999) || a.code.localeCompare(b.code))
  const have = new Set(list.map((c) => c.criteriaType))
  const left = SUGGESTIONS.filter((s) => !have.has(s.type))
  const oneAtATime = list.some((c) => c.isActive !== false && ONE_AT_A_TIME.includes(c.criteriaType))
  const fail = (e: unknown) => setMsg({ tone: 'error', text: problem(e) })

  // Swap with the neighbour: both get each other's place in the order.
  async function move(i: number, by: -1 | 1) {
    const a = list[i], b = list[i + by]
    if (!a || !b) return
    setMsg(null)
    try {
      await update.mutateAsync({ code: a.code, sequence: i + by + 1 })
      await update.mutateAsync({ code: b.code, sequence: i + 1 })
      // Keep the rest numbered 1, 2, 3… so the order is unambiguous.
      for (const [j, c] of list.entries()) {
        if (j !== i && j !== i + by && c.sequence !== j + 1) await update.mutateAsync({ code: c.code, sequence: j + 1 })
      }
    } catch (e) { fail(e) }
  }

  return (
    <Card><CardContent className="grid gap-3">
      <div className="flex items-center justify-between gap-2">
        <h2 className="text-sm font-semibold">Allocation criteria</h2>
        {manage && left.length > 0 && (
          <Button size="sm" variant="outline" disabled={busy} onClick={() => { setMsg(null); setAdding(true) }}><Plus /> Add criteria</Button>
        )}
      </div>
      <p className="text-xs text-muted-foreground">Lane match and priority order are always enabled. Optional rules refine which carriers are asked.</p>
      {msg && <Note tone={msg.tone}>{msg.text}</Note>}
      <ol className="grid gap-2">
        {list.map((c, i) => (
          <li key={c.code} className="flex items-start gap-2 rounded-md border p-2 text-sm">
            <input type="checkbox" className="mt-0.5 size-4 shrink-0 accent-[var(--primary)]" disabled={!manage || busy || !c.removable} checked={!c.removable || c.isActive !== false}
              aria-label={`Use ${c.name ?? c.criteriaType}`}
              onChange={(e) => { setMsg(null); update.mutate({ code: c.code, isActive: e.target.checked }, { onError: fail }) }} />
            <span className="min-w-0 flex-1">
              <span className="font-medium">{offerWords(c.name) || c.criteriaType}</span>
              {c.description && <span className="block text-xs text-muted-foreground">{offerWords(c.description)}</span>}
            </span>
            {manage && (
              <span className="flex shrink-0 flex-col items-end gap-0.5">
                <span className="flex">
                  <Button type="button" size="icon" variant="ghost" className="size-7" disabled={busy || i === 0} aria-label={`Move ${c.name} up`} onClick={() => move(i, -1)}><ArrowUp /></Button>
                  <Button type="button" size="icon" variant="ghost" className="size-7" disabled={busy || i === list.length - 1} aria-label={`Move ${c.name} down`} onClick={() => move(i, 1)}><ArrowDown /></Button>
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

      {adding && (
        <Dialog title="Add allocation criteria" onClose={() => { if (!add.isPending) setAdding(false) }}>
          <p className="mb-3 text-sm text-muted-foreground">Pick a rule. It is added at the bottom of the list, switched on. You can reorder, switch off or remove it later.</p>
          {add.isError && <Note tone="error">{problem(add.error)}</Note>}
          <div className="grid gap-3">
            {left.map((s) => (
              <section key={s.type} className="grid gap-1.5 rounded-lg border p-3 text-sm">
                <div className="flex items-start justify-between gap-3">
                  <h3 className="font-semibold">{s.title}</h3>
                  <Button size="sm" disabled={add.isPending} aria-label={`Add ${s.title}`}
                    onClick={() => add.mutate(s.type, { onSuccess: () => { setAdding(false); setMsg({ tone: 'good', text: `${s.title} added and switched on.` }) } })}>
                    <Plus /> Add
                  </Button>
                </div>
                <p>{s.what}</p>
                <p className="text-muted-foreground"><span className="font-medium text-foreground">Example: </span>{s.example}</p>
                <p className="text-xs text-muted-foreground">{s.needs}</p>
                {ONE_AT_A_TIME.includes(s.type) && <p className="text-xs text-muted-foreground">Carriers sharing a priority are then asked one at a time.</p>}
              </section>
            ))}
          </div>
        </Dialog>
      )}
      {removing && (
        <Dialog title="Remove allocation criteria" onClose={() => { if (!remove.isPending) setRemoving(null) }}>
          <p className="mb-4 text-sm">Remove “{removing.name}”? New offers stop using it. You can add it again later.</p>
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
