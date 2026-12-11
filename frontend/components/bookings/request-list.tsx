'use client'

import { useState } from 'react'
import { Minus, Plus } from 'lucide-react'
import { CLOSED_REQUEST, inr, isBidding, timeLeft, when, type Bid, type BookingRequest } from '@/lib/bookings'
import { useRequest } from '@/hooks/use-bookings'
import { Button } from '@/components/ui/button'
import { BidTable } from './bid-table'
import { Note, problem, StatusPill } from './parts'

const deadline = (r: BookingRequest) =>
  isBidding(r.statusCode) ? timeLeft(r.expiryDatetime)
    : r.statusCode === 'BR_VEHICLE_INFO_PENDING' && r.vehicleInfoDueAt ? `Vehicle info due ${when(r.vehicleInfoDueAt)}`
    : CLOSED_REQUEST.includes(r.statusCode ?? '') || r.statusCode === 'BR_CONFIRMED' ? `Offers closed ${when(r.expiryDatetime)}`
    : ''

const rowClass = 'grid flex-1 items-center gap-x-4 gap-y-1 py-3 pr-4 text-left focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring'

/** One line per request, stacked, so any number of them stays readable. The plus button shows the bids underneath. */
export function RequestList({ requests, onOpen }: { requests: BookingRequest[]; onOpen: (code: string) => void }) {
  const [expanded, setExpanded] = useState<Set<string>>(new Set())
  const toggle = (code: string) => setExpanded((old) => {
    const next = new Set(old)
    if (!next.delete(code)) next.add(code)
    return next
  })

  return (
    <ul className="divide-y overflow-hidden rounded-lg border bg-card">
      {requests.map((r) => {
        const isOpen = expanded.has(r.code)
        return (
          <li key={r.code}>
            <div className="flex items-stretch hover:bg-muted/40">
              <button type="button" aria-expanded={isOpen} aria-label={`${isOpen ? 'Hide' : 'Show'} offers of ${r.code}`} onClick={() => toggle(r.code)}
                className="grid w-12 shrink-0 place-items-center focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring">
                <span className="grid size-6 place-items-center rounded-md border bg-card">{isOpen ? <Minus className="size-3.5" /> : <Plus className="size-3.5" />}</span>
              </button>
              <button type="button" onClick={() => onOpen(r.code)} className={`${rowClass} md:grid-cols-[minmax(0,2.6fr)_minmax(0,0.9fr)_minmax(0,1fr)_minmax(0,1.1fr)]`}>
                <span className="min-w-0">
                  <span className="block truncate text-sm font-semibold">{r.originBranchName} → {r.destinationBranchName}</span>
                  <span className="block text-xs text-muted-foreground"><span className="font-mono">{r.code}</span> · {r.vehicleTypeName} · pickup {when(r.appointmentTime)}</span>
                </span>
                <span><StatusPill code={r.statusCode} />{r.expiryReasonName && <span className="mt-0.5 block text-[11px] text-muted-foreground">{r.expiryReasonName}</span>}</span>
                <span className="text-xs text-muted-foreground">
                  {r.acceptedCount ?? 0}/{r.bidCount ?? 0} accepted
                  {r.bestRate != null && <span className="ml-2 font-mono text-sm font-medium text-foreground">{inr(r.bestRate)}</span>}
                </span>
                <span className="text-xs text-muted-foreground md:text-right">{deadline(r)}</span>
              </button>
            </div>
            {isOpen && <ExpandedBids code={r.code} onOpen={() => onOpen(r.code)} />}
          </li>
        )
      })}
    </ul>
  )
}

function ExpandedBids({ code, onOpen }: { code: string; onOpen: () => void }) {
  const { data: r, error } = useRequest(code)
  const [notice, setNotice] = useState<{ tone: 'good' | 'error'; text: string } | null>(null)
  return (
    <div className="border-t bg-muted/30 py-3 pl-12 pr-4">
      {notice && <Note tone={notice.tone}>{notice.text}</Note>}
      {r ? <BidTable r={r} onNotice={setNotice} /> : error ? <Note tone="error">{problem(error)}</Note> : <p className="text-sm text-muted-foreground">Loading offers…</p>}
      <Button size="sm" variant="outline" className="mt-2" onClick={onOpen}>Open full details</Button>
    </div>
  )
}

/** The vendor's bids, one line each. */
export function BidList({ bids, onOpen }: { bids: Bid[]; onOpen: (code: string) => void }) {
  return (
    <ul className="divide-y overflow-hidden rounded-lg border bg-card">
      {bids.map((b) => {
        const r = b.request
        const note = b.statusCode === 'BB_PENDING' && isBidding(r?.statusCode) ? timeLeft(b.expiryDatetime ?? r?.expiryDatetime)
          : b.statusCode === 'BB_APPROVED' && r?.vehicleInfoDueAt ? `Vehicle info due ${when(r.vehicleInfoDueAt)}`
          : b.rank != null ? `Rank ${b.rank}` : ''
        return (
          <li key={b.code} className="flex hover:bg-muted/40">
            <button type="button" onClick={() => onOpen(b.code)} className={`${rowClass} pl-4 md:grid-cols-[minmax(0,2.6fr)_minmax(0,0.9fr)_minmax(0,1fr)_minmax(0,1.1fr)]`}>
              <span className="min-w-0">
                <span className="block truncate text-sm font-semibold">{r?.originBranchName} → {r?.destinationBranchName}</span>
                <span className="block text-xs text-muted-foreground"><span className="font-mono">{b.bookingRequestCode}</span> · {r?.vehicleTypeName} · pickup {when(r?.appointmentTime)}</span>
              </span>
              <span><StatusPill code={b.statusCode} />{b.expiryReasonName && <span className="mt-0.5 block text-[11px] text-muted-foreground">{b.expiryReasonName}</span>}</span>
              <span className="font-mono text-sm font-medium">{b.rate != null ? inr(b.rate) : ''}</span>
              <span className="text-xs text-muted-foreground md:text-right">{note}</span>
            </button>
          </li>
        )
      })}
    </ul>
  )
}

export const PAGE_SIZE = 20

/** Always shown, so the count is visible even when everything fits on one page. */
export function Pager({ page, total, onPage }: { page: number; total: number; onPage: (p: number) => void }) {
  const pages = Math.max(1, Math.ceil(total / PAGE_SIZE))
  return (
    <nav className="mt-4 flex flex-wrap items-center justify-between gap-2 text-sm" aria-label="Pages">
      <span className="text-muted-foreground">{total === 0 ? '0' : `${(page - 1) * PAGE_SIZE + 1}–${Math.min(page * PAGE_SIZE, total)} of ${total}`}</span>
      <span className="flex items-center gap-2">
        <span className="text-muted-foreground">Page {page} of {pages}</span>
        <Button size="sm" variant="outline" disabled={page <= 1} onClick={() => onPage(page - 1)}>Previous</Button>
        <Button size="sm" variant="outline" disabled={page >= pages} onClick={() => onPage(page + 1)}>Next</Button>
      </span>
    </nav>
  )
}
