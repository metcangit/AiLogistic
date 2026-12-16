'use client'

import { useState } from 'react'
import { Note, problem } from '@/components/bookings/parts'
import { LoadingRows, QueryError } from '@/components/query-state'
import { Badge } from '@/components/ui/badge'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { SwitchField } from '@/components/ui/switch-field'
import { useAllocationRules, useDeactivateAllocationRule, useSaveAllocationRule, type AllocationRule } from '@/hooks/use-allocation-rules'

// Seeded rules (migration 000026). Manual approval is the default; switching it off makes First accepted offer the default.
const MANUAL_RULE = 'BAR-000001'
const AUTO_RULE = 'BAR-000002'

export function AllocationRulesCard() {
  const rules = useAllocationRules(true)
  const save = useSaveAllocationRule()
  const deactivate = useDeactivateAllocationRule()
  const [msg, setMsg] = useState<{ tone: 'good' | 'error'; text: string } | null>(null)
  const busy = save.isPending || deactivate.isPending

  const manualRule = rules.data?.find(r => r.code === MANUAL_RULE)
  const autoRule = rules.data?.find(r => r.code === AUTO_RULE)
  // Manual approval is on while its rule is the active default; scoped rules still apply to their own lanes.
  const manualOn = !!manualRule && manualRule.isActive !== false && manualRule.isDefault === true
  const hasScopedAutomatic = rules.data?.some(r => r.isActive !== false && r.strategy !== 'MANUAL' &&
    (r.originBranchCode || r.destinationBranchCode || r.vehicleTypeCode || r.customerCode))

  // The API refuses to leave the system without an active default, so the other rule takes over first.
  async function toggle(on: boolean) {
    setMsg(null)
    const target = on ? manualRule : autoRule
    if (!target) {
      setMsg({ tone: 'error', text: `The ${on ? 'Manual approval' : 'First accepted offer'} rule is missing. Run the demo seed or restore ${on ? MANUAL_RULE : AUTO_RULE}.` })
      return
    }
    try {
      await save.mutateAsync({ ...(target as AllocationRule), isActive: true, isDefault: true })
      if (!on && manualRule?.isActive !== false) await deactivate.mutateAsync(MANUAL_RULE)
      setMsg({ tone: 'good', text: on ? 'Manual approval switched on.' : 'Manual approval switched off. The first carrier to accept is approved automatically.' })
    } catch (e) {
      setMsg({ tone: 'error', text: problem(e) })
    }
  }

  return (
    <Card role="region" aria-label="Allocation rules">
      <CardHeader>
        <CardTitle>Allocation rules</CardTitle>
      </CardHeader>
      <CardContent className="grid gap-2 text-sm">
        {rules.isPending ? <LoadingRows /> : rules.isError ? <QueryError error={rules.error} what="load allocation rules" /> : (
          <>
            {msg && <Note tone={msg.tone}>{msg.text}</Note>}
            <SwitchField
              id="manual-approval"
              label={<span className="flex flex-wrap items-center gap-2">Manual approval{manualOn && <Badge>Default</Badge>}</span>}
              aria-label="Manual approval"
              hint={manualOn
                ? 'The dispatcher reviews carrier responses and decides which offer to approve.'
                : 'Off: the first carrier to accept an offer is approved automatically.'}
              checked={manualOn}
              disabled={busy}
              onChange={(e) => toggle(e.target.checked)}
            />
            {hasScopedAutomatic && <p className="text-muted-foreground">Previously configured automatic rules still apply to matching bookings.</p>}
            <p className="text-xs text-muted-foreground">Applies to new bookings. Existing bookings keep the rule they were created with.</p>
          </>
        )}
      </CardContent>
    </Card>
  )
}
