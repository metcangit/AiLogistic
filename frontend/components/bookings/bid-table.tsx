'use client'

import { Paged } from '@/components/list-toolbar'
import { offerCode, offerWords } from '@/lib/wording'
import { Fragment, useState } from 'react'
import { History } from 'lucide-react'
import { inr, timeLeft, when, type BookingRequest, type HistoryItem } from '@/lib/bookings'
import { useApprove } from '@/hooks/use-bookings'
import { useAuth } from '@/lib/auth'
import { can } from '@/lib/permissions'
import { Button } from '@/components/ui/button'
import { cn } from '@/lib/utils'
import { Note, problem, StatusPill } from './parts'

const approvedText = (vendor: string | null | undefined, n: number) =>
  `${vendor} approved. ${n === 0 ? 'No other offers to reject.' : n === 1 ? '1 other offer rejected.' : `${n} other offers rejected.`}`

/** The bids of one request, with Approve where allowed. Used by the expanded row and the side panel. */
export function BidTable({ r, onNotice }: { r: BookingRequest; onNotice: (n: { tone: 'good' | 'error'; text: string }) => void }) {
  const { user } = useAuth()
  const approve = useApprove()
  const [logOf, setLogOf] = useState<string | null>(null) // the bid whose history is open
  const rateMode = r.bidMode === 'ACCEPT_WITH_RATE'
  const canApprove = r.statusCode === 'BR_PENDING_APPROVAL' && can(user?.role, 'bookings:approve')
  // Lowest priority number first; within a priority, best rank first.
  const bids = [...(r.bids ?? [])].sort((a, b) => (a.priority ?? 99) - (b.priority ?? 99) || (a.rank ?? 999) - (b.rank ?? 999))

  return (
    <>
      {canApprove && <Note>Approve one accepted offer. All other open offers are rejected automatically.</Note>}
      <Paged rows={bids} size={10} hideSingle noun="offers">{(pageBids) => (
      <div className="overflow-x-auto">
        <table className="w-full text-sm">
          <thead className="text-xs text-muted-foreground">
            <tr className="border-b">
              <th className="py-1.5 pr-2 text-left font-medium">Rank</th>
              <th className="py-1.5 pr-2 text-left font-medium">Vendor</th>
              <th className="hidden py-1.5 pr-2 text-left font-medium sm:table-cell">Status</th>
              {rateMode && <th className="py-1.5 pr-2 text-left font-medium">Rate</th>}
              {rateMode && <th className="hidden py-1.5 pr-2 text-left font-medium sm:table-cell">Submissions</th>}
              <th />
            </tr>
          </thead>
          <tbody>
            {pageBids.map((b) => (
              <Fragment key={b.code}>
              <tr className={cn('border-b last:border-0', b.isApproved && 'bg-success/8')}>
                <td className="py-2.5 pr-2">
                  {b.rank != null ? <span className={cn('inline-grid size-6 place-items-center rounded-full text-xs font-semibold', b.rank === 1 ? 'bg-success text-success-foreground' : 'tone-info')}>{b.rank}</span> : <span className="text-muted-foreground">-</span>}
                </td>
                <td className="py-2.5 pr-2">
                  <div className="font-medium">{b.vendorName}</div>
                  <div className="font-mono text-[11px] text-muted-foreground">{offerCode(b.code)}</div>
                  {b.priority != null && <div className="text-[11px] text-muted-foreground">Priority {b.priority}{b.statusCode === 'BB_PENDING' && b.expiryDatetime ? ` · ${timeLeft(b.expiryDatetime)}` : ''}</div>}
                  {/* On phones status and submission count move into the vendor and rate cells so Approve stays visible. */}
                  <div className="mt-1 sm:hidden"><StatusPill code={b.statusCode} /></div>
                </td>
                <td className="hidden py-2.5 pr-2 sm:table-cell"><StatusPill code={b.statusCode} />{b.expiryReasonName && <div className="mt-0.5 text-[11px] text-muted-foreground">{b.expiryReasonName}</div>}</td>
                {rateMode && (
                  <td className="whitespace-nowrap py-2.5 pr-2 font-mono">
                    {inr(b.rate)}
                    <div className="font-sans text-[11px] text-muted-foreground sm:hidden">{b.responseCount ?? 0}/{r.maxBidResponses} submissions</div>
                  </td>
                )}
                {rateMode && <td className="hidden py-2.5 pr-2 font-mono sm:table-cell">{b.responseCount ?? 0}/{r.maxBidResponses}</td>}
                <td className="py-2.5 text-right">
                  {canApprove && b.statusCode === 'BB_ACCEPTED' && (
                    <Button size="sm" disabled={approve.isPending}
                      onClick={() => approve.mutate({ code: b.code }, {
                        onSuccess: (x) => onNotice({ tone: 'good', text: approvedText(b.vendorName, x.rejectedBidCodes?.length ?? 0) }),
                        onError: (e) => onNotice({ tone: 'error', text: problem(e) }),
                      })}>
                      Approve
                    </Button>
                  )}
                  {b.isApproved && b.approvedBy && <span className="text-xs text-muted-foreground">by {b.approvedBy}</span>}
                  {(b.vehicleCode || b.vehicleNumber) && <div className="text-xs text-muted-foreground">{b.vehicleNumber ?? b.vehicleCode} · {b.driverName ?? b.driverCode}{b.driverPhone ? ` (${b.driverPhone})` : ''}{b.helperDriverName ? ` + ${b.helperDriverName}` : ''}</div>}
                  <Button size="sm" variant="ghost" className="mt-1 text-muted-foreground" aria-expanded={logOf === b.code}
                    aria-label={`History of ${offerCode(b.code)}`} onClick={() => setLogOf(logOf === b.code ? null : b.code)}>
                    <History />History
                  </Button>
                </td>
              </tr>
              {logOf === b.code && (
                <tr className="border-b bg-muted/40 last:border-0">
                  <td />
                  <td colSpan={rateMode ? 5 : 3} className="py-2.5 pr-2">
                    <BidLog items={(r.history ?? []).filter((h) => h.bookingBidCode === b.code)} />
                  </td>
                </tr>
              )}
              </Fragment>
            ))}
          </tbody>
        </table>
      </div>
      )}</Paged>
      {canApprove && !bids.some((b) => b.statusCode === 'BB_ACCEPTED') && <Note>No accepted offers yet.</Note>}
    </>
  )
}

/** One bid's steps, newest first. */
function BidLog({ items }: { items: HistoryItem[] }) {
  if (items.length === 0) return <p className="text-xs text-muted-foreground">No history recorded for this offer.</p>
  return (
    <Paged rows={items} size={10} hideSingle noun="steps">{(pageItems) => (
    <ol className="grid gap-2">
      {pageItems.map((h, i) => (
        <li key={i} className="relative pl-4">
          <span className="absolute left-0 top-1.5 size-2 rounded-full bg-primary" aria-hidden />
          <div className="text-sm">{offerWords(h.text)}</div>
          {h.remarks && <div className="text-xs text-muted-foreground">“{h.remarks}”</div>}
          <div className="text-[11px] text-muted-foreground">{when(h.at)} · {h.actor}</div>
        </li>
      ))}
    </ol>
    )}</Paged>
  )
}
