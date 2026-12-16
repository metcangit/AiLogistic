'use client'

import { LoadingRows, QueryError } from '@/components/query-state'
import { Badge, StatusBadge } from '@/components/ui/badge'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { useAllocationRules } from '@/hooks/use-allocation-rules'

export function AllocationRulesCard() {
  const rules = useAllocationRules(true)
  const applicable = rules.data?.filter(r => r.isActive !== false &&
    (r.isDefault || r.originBranchCode || r.destinationBranchCode || r.vehicleTypeCode || r.customerCode))
  const manual = applicable?.filter(r => r.strategy === 'MANUAL')
  const hasAutomaticRules = applicable?.some(r => r.strategy !== 'MANUAL')

  return (
    <Card role="region" aria-label="Allocation rules">
      <CardHeader>
        <CardTitle>Allocation rules</CardTitle>
      </CardHeader>
      <CardContent className="grid gap-2 text-sm">
        {rules.isPending ? <LoadingRows /> : rules.isError ? <QueryError error={rules.error} what="load allocation rules" /> : (
          <>
            <div className="flex flex-wrap items-center gap-2">
              <span className="font-medium">Manual approval</span>
              {manual?.some(r => r.isDefault) && <Badge>Default</Badge>}
              <StatusBadge active={!!manual?.length} />
            </div>
            <p className="text-muted-foreground">The dispatcher reviews carrier responses and decides which offer to approve.</p>
            {hasAutomaticRules && <p className="text-muted-foreground">Previously configured automatic rules still apply to matching bookings.</p>}
          </>
        )}
      </CardContent>
    </Card>
  )
}
