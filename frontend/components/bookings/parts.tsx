'use client'

import { useEffect, useRef, type ReactNode } from 'react'
import { X } from 'lucide-react'
import { ApiError } from '@/lib/api'
import { CLOSED_REQUEST, inr, isBidding, MODE_LABEL, timeLeft, when, type Bid, type BookingRequest } from '@/lib/bookings'
import { useStatuses } from '@/hooks/use-bookings'
import { cn } from '@/lib/utils'

/** Status name and colour come from GET /statuses, so a new status needs no frontend release. */
export function StatusPill({ code, className }: { code?: string | null; className?: string }) {
  const { data } = useStatuses()
  const s = data?.find((x) => x.code === code)
  return (
    <span className={cn('inline-flex items-center whitespace-nowrap rounded-full px-2 py-0.5 text-xs font-medium', `tone-${s?.tone ?? 'mute'}`, className)}>
      {s?.name ?? code ?? '-'}
    </span>
  )
}

/** One bar per vendor the request was sent to, coloured by where their bid stands. */
export function BidBars({ r }: { r: BookingRequest }) {
  const n = Math.max(r.bidCount ?? 0, 1)
  const accepted = r.acceptedCount ?? 0
  const cls = (i: number) => {
    switch (r.statusCode) {
      case 'BR_VEHICLE_INFO_PENDING': return i === 0 ? 'bar-win' : 'bar-no'
      case 'BR_CONFIRMED': return i === 0 ? 'bar-ok' : 'bar-no'
      case 'BR_REJECTED': return 'bar-no'
      case 'BR_EXPIRED': case 'BR_CANCELLED': return 'bar-off'
      default: return i < accepted ? 'bar-acc' : ''
    }
  }
  return <div className="flex gap-1" aria-hidden>{Array.from({ length: n }, (_, i) => <i key={i} className={cn('bar', cls(i))} />)}</div>
}

const card = 'flex w-full flex-col gap-2 rounded-lg border bg-card p-3 text-left shadow-xs transition-colors hover:border-foreground/25 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring'

export function RequestCard({ r, onOpen }: { r: BookingRequest; onOpen: () => void }) {
  const closed = CLOSED_REQUEST.includes(r.statusCode ?? '')
  const deadline = isBidding(r.statusCode) ? timeLeft(r.bidExpiresAt)
    : r.statusCode === 'BR_VEHICLE_INFO_PENDING' && r.vehicleInfoDueAt ? `Vehicle info due ${when(r.vehicleInfoDueAt)}`
    : `Bidding closed ${when(r.bidExpiresAt)}`
  return (
    <button className={card} onClick={onOpen}>
      <div className="flex items-center justify-between gap-2">
        <span className="whitespace-nowrap font-mono text-xs text-muted-foreground">{r.code}</span>
        {closed && <StatusPill code={r.statusCode} />}
      </div>
      <div className="text-sm font-semibold leading-snug">{r.originBranchName} → {r.destinationBranchName}</div>
      <div className="text-xs text-muted-foreground">{r.vehicleTypeName} · pickup {when(r.appointmentTime)}</div>
      <BidBars r={r} />
      <div className="flex items-baseline justify-between gap-2 text-xs text-muted-foreground">
        <span className="whitespace-nowrap">{r.acceptedCount ?? 0}/{r.bidCount ?? 0} accepted</span>
        {r.bestRate != null && <span className="font-mono text-sm font-medium text-foreground">{inr(r.bestRate)}</span>}
      </div>
      <div className="text-xs text-muted-foreground">{deadline}</div>
    </button>
  )
}

export function BidCard({ b, onOpen }: { b: Bid; onOpen: () => void }) {
  const r = b.request
  return (
    <button className={card} onClick={onOpen}>
      <div className="flex items-center justify-between gap-2">
        <span className="font-mono text-xs text-muted-foreground">{b.bookingRequestCode}</span>
        <StatusPill code={b.statusCode} />
      </div>
      <div className="text-sm font-semibold">{r?.originBranchName} → {r?.destinationBranchName}</div>
      <div className="text-xs text-muted-foreground">{r?.vehicleTypeName} · pickup {when(r?.appointmentTime)}</div>
      <div className="flex items-baseline justify-between gap-2 text-xs text-muted-foreground">
        <span>
          {b.statusCode === 'BB_PENDING' && isBidding(r?.statusCode) ? timeLeft(r?.bidExpiresAt)
            : b.statusCode === 'BB_APPROVED' && r?.vehicleInfoDueAt ? `Vehicle info due ${when(r.vehicleInfoDueAt)}`
            : b.rank != null ? `Rank ${b.rank}` : ''}
        </span>
        {b.rate != null ? <span className="font-mono text-sm font-medium text-foreground">{inr(b.rate)}</span> : <span className="whitespace-nowrap">{r?.bidMode && MODE_LABEL[r.bidMode]}</span>}
      </div>
    </button>
  )
}

export function PillTabs({ tabs, value, onChange }: { tabs: { id: string; label: string; count?: number }[]; value: string; onChange: (id: string) => void }) {
  return (
    <div className="mb-4 flex flex-wrap gap-1.5" role="tablist">
      {tabs.map((t) => (
        <button key={t.id} role="tab" aria-selected={value === t.id} onClick={() => onChange(t.id)}
          className={cn('rounded-full border px-3 py-1 text-sm font-medium transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring',
            value === t.id ? 'border-primary bg-primary text-primary-foreground' : 'bg-card hover:bg-muted')}>
          {t.label}{t.count != null && <span className={cn('ml-1.5', value === t.id ? 'opacity-85' : 'text-muted-foreground')}>{t.count}</span>}
        </button>
      ))}
    </div>
  )
}

function useEscape(onClose: () => void) {
  useEffect(() => {
    const h = (e: KeyboardEvent) => e.key === 'Escape' && onClose()
    window.addEventListener('keydown', h)
    return () => window.removeEventListener('keydown', h)
  }, [onClose])
}

export function SidePanel({ title, meta, onClose, children }: { title: ReactNode; meta?: ReactNode; onClose: () => void; children: ReactNode }) {
  useEscape(onClose)
  const ref = useRef<HTMLDivElement>(null)
  useEffect(() => ref.current?.focus(), [])
  return (
    <div className="fixed inset-0 z-40 flex justify-end bg-black/40" onClick={onClose}>
      <aside ref={ref} tabIndex={-1} role="dialog" aria-modal className="h-full w-full max-w-xl overflow-y-auto bg-card shadow-2xl outline-none animate-in slide-in-from-right-6 duration-200" onClick={(e) => e.stopPropagation()}>
        <header className="sticky top-0 z-10 flex items-start justify-between gap-3 border-b bg-card px-5 py-4">
          <div className="grid gap-1.5">
            <h2 className="font-mono text-lg font-semibold">{title}</h2>
            {meta && <div className="flex flex-wrap items-center gap-2 text-sm">{meta}</div>}
          </div>
          <button onClick={onClose} className="rounded-md border px-2.5 py-1 text-sm hover:bg-muted" aria-label="Close panel">
            <span className="sr-only sm:not-sr-only">Close</span><X className="size-4 sm:hidden" />
          </button>
        </header>
        <div className="px-5 pb-8 pt-4">{children}</div>
      </aside>
    </div>
  )
}

export function Dialog({ title, onClose, children }: { title: string; onClose: () => void; children: ReactNode }) {
  useEscape(onClose)
  return (
    <div className="fixed inset-0 z-40 grid place-items-center bg-black/40 p-4" onClick={onClose}>
      <div role="dialog" aria-modal aria-label={title} className="max-h-[94vh] w-full max-w-xl overflow-y-auto rounded-xl bg-card p-6 shadow-2xl" onClick={(e) => e.stopPropagation()}>
        <h2 className="mb-4 text-lg font-semibold">{title}</h2>
        {children}
      </div>
    </div>
  )
}

export function Facts({ items }: { items: [string, ReactNode][] }) {
  return (
    <dl className="grid grid-cols-1 gap-x-6 gap-y-3 sm:grid-cols-2">
      {items.map(([k, v]) => (
        <div key={k}><dt className="text-xs text-muted-foreground">{k}</dt><dd className="mt-0.5 text-sm font-medium">{v ?? '-'}</dd></div>
      ))}
    </dl>
  )
}

export const SectionLabel = ({ children }: { children: ReactNode }) => (
  <h3 className="mb-2 mt-6 text-[11px] font-semibold uppercase tracking-wider text-muted-foreground">{children}</h3>
)

export const Note = ({ tone = 'mute', children }: { tone?: 'mute' | 'good' | 'error'; children: ReactNode }) => (
  <p role={tone === 'error' ? 'alert' : undefined} className={cn('mb-3 rounded-md px-3 py-2 text-sm',
    tone === 'good' ? 'tone-good' : tone === 'error' ? 'border border-destructive/30 bg-destructive/8 text-destructive' : 'bg-muted text-muted-foreground')}>
    {children}
  </p>
)

/** API refusals carry a stable code; the message is written for people. */
export function problem(e: unknown) {
  if (e instanceof ApiError) {
    if (e.code === 'STALE_VERSION' || e.code === 'INVALID_TRANSITION') return `${e.message} The panel now shows the latest state.`
    return e.message
  }
  return 'Can’t reach the server. Check that the API is running.'
}

export const selectClass = 'flex h-9 w-full rounded-md border border-input bg-card px-3 text-sm focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring'
