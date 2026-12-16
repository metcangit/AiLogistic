'use client'

import { Paged } from '@/components/list-toolbar'
import { useState, type FormEvent } from 'react'
import Link from 'next/link'
import { AllocationCriteriaCard } from '@/components/allocation-criteria'
import { AllocationRulesCard } from '@/components/allocation-rules'
import { NoAccess, PageHeader } from '@/components/app-shell'
import { Note, problem, selectClass } from '@/components/bookings/parts'
import { LoadingRows, QueryError } from '@/components/query-state'
import { StatusBadge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Field } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { useBranches } from '@/hooks/use-locations'
import { useCarriers } from '@/hooks/use-fleet'
import { useBidConfig, useVehicleTypes } from '@/hooks/use-bookings'
import { useBroadcastSettings, useCriteria, usePriorities, useUpdateBroadcastSettings, type BroadcastSettings } from '@/hooks/use-priorities'
import { useAuth } from '@/lib/auth'
import { can } from '@/lib/permissions'

export default function BidAllocationPage() {
  const { user } = useAuth()
  const manage = can(user?.role, 'bid_priorities:manage')
  if (!can(user?.role, 'bid_priorities:read')) return <><PageHeader title="Offer allocation" /><NoAccess what="view offer allocation" /></>

  return <>
    <PageHeader title="Offer allocation" />
    <div className="grid items-start gap-4 lg:grid-cols-2">
      <PrioritySection manage={manage} />
      <div className="grid gap-4">
        <BroadcastSection manage={manage} />
        <CapacitySection />
        {can(user?.role, 'bid_allocation_rules:manage') && <AllocationRulesCard />}
      </div>
    </div>
  </>
}

function PrioritySection({ manage }: { manage: boolean }) {
  const priorities = usePriorities()
  const branches = useBranches()
  const carriers = useCarriers()
  const types = useVehicleTypes()
  const broadcast = useBroadcastSettings()
  const name = (items: { code: string; name?: string | null }[] | undefined, code: string) =>
    items?.find((item) => item.code === code)?.name ?? code
  const lanes = new Map<string, { label: string; tiers: Map<number, string[]> }>()
  for (const entry of priorities.data ?? []) {
    if (entry.isActive !== true) continue
    const key = [entry.originBranchCode, entry.destinationBranchCode, entry.vehicleTypeCode].join('|')
    let lane = lanes.get(key)
    if (!lane) {
      lane = {
        label: `${name(branches.data, entry.originBranchCode)} → ${name(branches.data, entry.destinationBranchCode)} · ${name(types.data, entry.vehicleTypeCode)}`,
        tiers: new Map(),
      }
      lanes.set(key, lane)
    }
    lane.tiers.set(entry.priority, [...(lane.tiers.get(entry.priority) ?? []), name(carriers.data, entry.carrierCode)])
  }

  return (
    <section className="grid gap-4">
      <Card>
        <CardHeader>
          <CardTitle>Allocation priority</CardTitle>
          <CardDescription>When Carrier priority is on, tier 1 is asked first in tier-by-tier mode. Carriers in the same tier are asked together unless an optional ordering rule applies.</CardDescription>
        </CardHeader>
        <CardContent className="grid gap-4">
          {priorities.isPending ? <LoadingRows /> : priorities.isError ? <QueryError error={priorities.error} what="load carrier tiers" />
            : lanes.size === 0 ? <p className="text-sm text-muted-foreground">No active carrier priorities.</p> : (
              <Paged rows={[...lanes]} size={10} hideSingle noun="lanes">{(pageRows) => (
              <ul className="divide-y rounded-md border">
                {pageRows.map(([key, lane]) => (
                  <li key={key} className="grid gap-2 p-3 text-sm">
                    <p className="font-medium">{lane.label}</p>
                    <ol className="grid gap-1 text-muted-foreground">
                      {[...lane.tiers].sort(([a], [b]) => a - b).map(([tier, names]) => (
                        <li key={tier}><span className="font-medium text-foreground">Tier {tier}</span> · {names.join(', ')}</li>
                      ))}
                    </ol>
                  </li>
                ))}
              </ul>
              )}</Paged>
          )}
          <Button asChild variant="outline" className="w-fit"><Link href="/bid-priorities">Manage carrier priorities</Link></Button>
        </CardContent>
      </Card>
      <AllocationCriteriaCard manage={manage} allAtOnce={broadcast.data?.mode === 'ALL_AT_ONCE'} />
    </section>
  )
}

function BroadcastSection({ manage }: { manage: boolean }) {
  const settings = useBroadcastSettings()
  const defaults = useBidConfig()
  const update = useUpdateBroadcastSettings()
  const [draft, setDraft] = useState<BroadcastSettings | null>(null)
  const current = draft ?? settings.data

  function submit(e: FormEvent) {
    e.preventDefault()
    if (!manage || !current || update.isPending) return
    update.mutate(current, { onSuccess: () => setDraft(null) })
  }

  return (
    <Card>
      <CardHeader>
        <CardTitle>Offer broadcast</CardTitle>
        <CardDescription>Set how new bookings send offers to eligible carriers.</CardDescription>
      </CardHeader>
      <CardContent>
        {settings.isPending ? <LoadingRows /> : settings.isError ? <QueryError error={settings.error} what="load broadcast settings" /> : current && (
          <form onSubmit={submit} className="grid gap-4">
            <Field id="bid-broadcast-mode" label="Broadcast mode">
              <select className={selectClass} value={current.mode} disabled={!manage || update.isPending}
                onChange={(e) => { update.reset(); setDraft({ ...current, mode: e.target.value === 'ALL_AT_ONCE' ? 'ALL_AT_ONCE' : 'TIER_BY_TIER' }) }}>
                <option value="ALL_AT_ONCE">All at once</option>
                <option value="TIER_BY_TIER">Tier by tier</option>
              </select>
            </Field>
            {current.mode === 'TIER_BY_TIER' && (
              <Field id="bid-tier-wait" label="Wait time per tier (minutes)" hint="Leave blank to use the system default.">
                <Input type="number" min="1" max="10080" step="1" value={current.tierWaitMinutes ?? ''}
                  placeholder={String(defaults.data?.bidExpiryMin ?? '')} disabled={!manage || update.isPending}
                  onChange={(e) => { update.reset(); setDraft({ ...current, tierWaitMinutes: e.target.value ? e.target.valueAsNumber : null }) }} />
              </Field>
            )}
            {update.isError && <Note tone="error">{problem(update.error)}</Note>}
            {update.isSuccess && <Note tone="good">Broadcast settings saved.</Note>}
            {manage && <Button className="w-fit" disabled={!draft || update.isPending}>Save broadcast settings</Button>}
          </form>
        )}
      </CardContent>
    </Card>
  )
}

function CapacitySection() {
  const criteria = useCriteria()
  const capacity = criteria.data?.find((item) => item.criteriaType === 'CAPACITY_ON_DATE')
  return (
    <Card>
      <CardHeader>
        <CardTitle>Vehicle capacity</CardTitle>
        <CardDescription>When enabled, carriers without a free vehicle of the requested type on the pickup date are skipped.</CardDescription>
      </CardHeader>
      <CardContent className="grid gap-3">
        {criteria.isPending ? <LoadingRows /> : criteria.isError ? <QueryError error={criteria.error} what="load capacity criteria" /> : (
          <>
            <div className="flex flex-wrap items-center gap-2 text-sm">
              Vehicle capacity <StatusBadge active={!!capacity && capacity.isActive !== false} />
            </div>
            {!capacity && <p className="text-sm text-muted-foreground">Turn on Vehicle capacity under Allocation criteria.</p>}
          </>
        )}
        <Button asChild variant="outline" className="w-fit"><Link href="/vehicle-capacity">View vehicle capacity</Link></Button>
      </CardContent>
    </Card>
  )
}
