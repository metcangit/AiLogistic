'use client'

import { useState } from 'react'
import { Loader2 } from 'lucide-react'
import { useAuth } from '@/lib/auth'
import { can } from '@/lib/permissions'
import { APPROVAL_LABEL, inr, isBidding, MODE_LABEL, timeLeft, when } from '@/lib/bookings'
import { useApprove, useCancelRequest, useRequest, useRunExpiry } from '@/hooks/use-bookings'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { cn } from '@/lib/utils'
import { Facts, Note, problem, SectionLabel, SidePanel, StatusPill } from './parts'

const rejectedText = (vendor: string | null | undefined, n: number) =>
  `${vendor} approved. ${n === 0 ? 'No other bids to reject.' : n === 1 ? '1 other bid rejected.' : `${n} other bids rejected.`}`
const expiryText = (n: number) =>
  n === 0 ? 'Expiry job ran. No request had passed its deadline.'
    : n === 1 ? 'Expiry job closed 1 request whose deadline had passed.'
    : `Expiry job closed ${n} requests whose deadline had passed.`

export function RequestPanel({ code, onClose }: { code: string; onClose: () => void }) {
  const { user } = useAuth()
  const { data: r, error } = useRequest(code)
  const approve = useApprove()
  const cancel = useCancelRequest()
  const expiry = useRunExpiry()
  const [confirmCancel, setConfirmCancel] = useState(false)
  const [remarks, setRemarks] = useState('')
  const [notice, setNotice] = useState<{ tone: 'good' | 'error'; text: string } | null>(null)

  if (!r) {
    return <SidePanel title={code} onClose={onClose}>{error ? <Note tone="error">{problem(error)}</Note> : <p className="text-sm text-muted-foreground">Loading…</p>}</SidePanel>
  }
  const rateMode = r.bidMode === 'ACCEPT_WITH_RATE'
  const canApprove = r.statusCode === 'BR_PENDING_APPROVAL' && can(user?.role, 'bookings:approve')
  const canCancel = ['BR_PENDING_BID', 'BR_PENDING_APPROVAL', 'BR_VEHICLE_INFO_PENDING'].includes(r.statusCode ?? '') && can(user?.role, 'bookings:cancel')
  const bidding = isBidding(r.statusCode)
  const done = (text: string) => setNotice({ tone: 'good', text })
  const failed = (e: unknown) => setNotice({ tone: 'error', text: problem(e) })

  return (
    <SidePanel title={r.code} onClose={onClose}
      meta={<><StatusPill code={r.statusCode} /><span className="text-muted-foreground">{r.approvalMode && APPROVAL_LABEL[r.approvalMode]}</span></>}>
      {notice && <Note tone={notice.tone}>{notice.text}</Note>}
      <Facts items={[
        ['Route', `${r.originBranchName} → ${r.destinationBranchName}`],
        ['Vehicle type', r.vehicleTypeName],
        ['Appointment', when(r.appointmentTime)],
        ['Delivery', when(r.deliveryTime)],
        ['Base rate', <span key="b" className="font-mono">{inr(r.baseRate)}</span>],
        ['Bid mode', r.bidMode ? `${MODE_LABEL[r.bidMode]}${rateMode ? ` · up to ${r.maxBidResponses} rate updates` : ''}` : '-'],
        ['Customer', r.customerName],
        [bidding ? 'Bidding closes' : 'Bidding closed', `${when(r.bidExpiresAt)}${bidding ? ` · ${timeLeft(r.bidExpiresAt)}` : ''}`],
        ...(r.vehicleInfoDueAt && r.statusCode === 'BR_VEHICLE_INFO_PENDING' ? [['Vehicle info due', when(r.vehicleInfoDueAt)] as [string, string]] : []),
      ]} />

      <SectionLabel>Bids</SectionLabel>
      {canApprove && <Note>Approve one accepted bid. All other open bids are rejected automatically.</Note>}
      <div className="overflow-x-auto">
        <table className="w-full text-sm">
          <thead className="text-xs text-muted-foreground">
            <tr className="border-b"><th className="py-1.5 pr-2 text-left font-medium">Rank</th><th className="py-1.5 pr-2 text-left font-medium">Vendor</th><th className="hidden py-1.5 pr-2 text-left font-medium sm:table-cell">Status</th>
              {rateMode && <th className="py-1.5 pr-2 text-left font-medium">Rate</th>}{rateMode && <th className="hidden py-1.5 pr-2 text-left font-medium sm:table-cell">Updates</th>}<th /></tr>
          </thead>
          <tbody>
            {r.bids?.map((b) => (
              <tr key={b.code} className={cn('border-b', b.isApproved && 'bg-success/8')}>
                <td className="py-2.5 pr-2">
                  {b.rank != null ? <span className={cn('inline-grid size-6 place-items-center rounded-full text-xs font-semibold', b.rank === 1 ? 'bg-success text-white' : 'tone-info')}>{b.rank}</span> : <span className="text-muted-foreground">-</span>}
                </td>
                <td className="py-2.5 pr-2">
                  <div className="font-medium">{b.vendorName}</div><div className="font-mono text-[11px] text-muted-foreground">{b.code}</div>
                  {/* On phones status and update count move into the vendor and rate cells so Approve stays visible. */}
                  <div className="mt-1 sm:hidden"><StatusPill code={b.statusCode} /></div>
                </td>
                <td className="hidden py-2.5 pr-2 sm:table-cell"><StatusPill code={b.statusCode} /></td>
                {rateMode && (
                  <td className="whitespace-nowrap py-2.5 pr-2 font-mono">
                    {inr(b.rate)}
                    <div className="font-sans text-[11px] text-muted-foreground sm:hidden">{b.responseCount ?? 0}/{r.maxBidResponses} updates</div>
                  </td>
                )}
                {rateMode && <td className="hidden py-2.5 pr-2 font-mono sm:table-cell">{b.responseCount ?? 0}/{r.maxBidResponses}</td>}
                <td className="py-2.5 text-right">
                  {canApprove && b.statusCode === 'BB_ACCEPTED' && (
                    <Button size="sm" disabled={approve.isPending}
                      onClick={() => approve.mutate({ code: b.code }, { onSuccess: (x) => done(rejectedText(b.vendorName, x.rejectedBidCodes?.length ?? 0)), onError: failed })}>
                      Approve
                    </Button>
                  )}
                  {b.isApproved && b.approvedBy && <span className="text-xs text-muted-foreground">by {b.approvedBy}</span>}
                  {b.vehicleCode && <div className="text-xs text-muted-foreground">{b.vehicleNumber ?? b.vehicleCode} · {b.driverName ?? b.driverCode}{b.helperDriverName ? ` + ${b.helperDriverName}` : ''}</div>}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      {canApprove && !r.bids?.some((b) => b.statusCode === 'BB_ACCEPTED') && <Note>No accepted bids yet.</Note>}

      {(canCancel || (bidding && can(user?.role, 'bookings:run_jobs'))) && (
        <div className="mt-4 flex flex-wrap items-center gap-2">
          {bidding && !confirmCancel && can(user?.role, 'bookings:run_jobs') && (
            <Button variant="outline" disabled={expiry.isPending}
              onClick={() => expiry.mutate(undefined, { onSuccess: (x) => done(expiryText(x.processed.length)), onError: failed })}>
              Run expiry job now
            </Button>
          )}
          {canCancel && (!confirmCancel ? (
            <Button variant="outline" className="border-destructive/50 text-destructive hover:bg-destructive/8" onClick={() => setConfirmCancel(true)}>Cancel request</Button>
          ) : (
            <>
              <Input className="min-w-40 flex-1" placeholder="Reason (optional)" aria-label="Reason for cancelling" value={remarks} onChange={(e) => setRemarks(e.target.value)} />
              <Button variant="destructive" disabled={cancel.isPending}
                onClick={() => cancel.mutate({ code: r.code, remarks }, { onSuccess: () => { setConfirmCancel(false); done(`${r.code} cancelled.`) }, onError: failed })}>
                {cancel.isPending && <Loader2 className="animate-spin" />}Confirm cancel
              </Button>
              <Button variant="outline" onClick={() => setConfirmCancel(false)}>Keep request</Button>
            </>
          ))}
        </div>
      )}

      <SectionLabel>History</SectionLabel>
      <ol className="grid gap-3">
        {r.history?.map((h, i) => (
          <li key={i} className="relative pl-5">
            <span className="absolute left-0 top-1.5 size-2.5 rounded-full bg-primary" aria-hidden />
            <div className="text-sm">{h.text}</div>
            <div className="text-[11px] text-muted-foreground">{when(h.at)} · {h.actor}</div>
          </li>
        ))}
      </ol>
    </SidePanel>
  )
}
