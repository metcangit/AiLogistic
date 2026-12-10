'use client'

import { offerWords } from '@/lib/wording'
import { useState } from 'react'
import { Loader2 } from 'lucide-react'
import { useAuth } from '@/lib/auth'
import { can } from '@/lib/permissions'
import { APPROVAL_LABEL, inr, isBidding, MODE_LABEL, timeLeft, when } from '@/lib/bookings'
import { useCancelRequest, useRebroadcast, useRequest, useRunExpiry } from '@/hooks/use-bookings'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { BidTable } from './bid-table'
import { Facts, Note, problem, SectionLabel, SidePanel, StatusPill } from './parts'

// The job does two things: bids past their own time expire (and the request moves to the next priority,
// or expires when none is left), and requests past their deadline close. Its answer lists every request it
// changed, so the message says "updated", not "closed".
const expiryText = (n: number) =>
  n === 0 ? 'Expiry job ran. Nothing was due.'
    : n === 1 ? 'Expiry job updated 1 request: expired offers moved it to the next priority, or it closed.'
    : `Expiry job updated ${n} requests: expired offers moved them to the next priority, or they closed.`

export function RequestPanel({ code, onClose }: { code: string; onClose: () => void }) {
  const { user } = useAuth()
  const { data: r, error } = useRequest(code)
  const cancel = useCancelRequest()
  const rebroadcast = useRebroadcast()
  const expiry = useRunExpiry()
  const [confirmCancel, setConfirmCancel] = useState(false)
  const [remarks, setRemarks] = useState('')
  const [notice, setNotice] = useState<{ tone: 'good' | 'error'; text: string } | null>(null)

  if (!r) {
    return <SidePanel title={code} onClose={onClose}>{error ? <Note tone="error">{problem(error)}</Note> : <p className="text-sm text-muted-foreground">Loading…</p>}</SidePanel>
  }
  const rateMode = r.bidMode === 'ACCEPT_WITH_RATE'
  const canCancel = ['BR_PENDING_BID', 'BR_PENDING_APPROVAL', 'BR_VEHICLE_INFO_PENDING'].includes(r.statusCode ?? '') && can(user?.role, 'bookings:cancel')
  const bidding = isBidding(r.statusCode)
  const canRebroadcast = bidding && can(user?.role, 'bookings:rebroadcast')
  const canRunExpiry = bidding && can(user?.role, 'bookings:run_jobs')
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
        ['Response mode', r.bidMode ? `${MODE_LABEL[r.bidMode]}${rateMode ? ` · up to ${r.maxBidResponses} rate updates` : ''}` : '-'],
        ['Customer', r.customerName],
        [bidding ? 'Offers close' : 'Offers closed', `${when(r.expiryDatetime)}${bidding ? ` · ${timeLeft(r.expiryDatetime)}` : ''}`],
        ...(bidding && r.currentPriority != null ? [['Asking priority', String(r.currentPriority)] as [string, string]] : []),
        ...(r.vehicleInfoDueAt && r.statusCode === 'BR_VEHICLE_INFO_PENDING' ? [['Vehicle info due', when(r.vehicleInfoDueAt)] as [string, string]] : []),
      ]} />

      <SectionLabel>Offers</SectionLabel>
      <BidTable r={r} onNotice={setNotice} />

      {(canCancel || canRebroadcast || canRunExpiry) && (
        <div className="mt-4 flex flex-wrap items-center gap-2">
          {canRebroadcast && !confirmCancel && (
            <Button variant="outline" disabled={rebroadcast.isPending}
              onClick={() => rebroadcast.mutate(r.code, {
                onSuccess: ({ addedBidCount }) => done(addedBidCount === 0
                  ? 'No new eligible carriers at this priority.'
                  : `Sent ${addedBidCount} new offer${addedBidCount === 1 ? '' : 's'}.`),
                onError: failed,
              })}>
              {rebroadcast.isPending && <Loader2 className="animate-spin" />}
              Rebroadcast
            </Button>
          )}
          {canRunExpiry && !confirmCancel && (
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
            <div className="text-sm">
              {offerWords(h.text)}
              {!!h.vendorNames?.length && <> — <span className="font-medium">{h.vendorNames.join(', ')}</span></>}
            </div>
            {h.remarks && <div className="text-xs text-muted-foreground">“{h.remarks}”</div>}
            <div className="text-[11px] text-muted-foreground">{when(h.at)} · {h.actor}</div>
          </li>
        ))}
      </ol>
    </SidePanel>
  )
}
