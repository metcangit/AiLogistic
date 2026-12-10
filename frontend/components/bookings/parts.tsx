'use client'

import { offerWords } from '@/lib/wording'
import { useEffect, useRef, type ReactNode } from 'react'
import { X } from 'lucide-react'
import { ApiError } from '@/lib/api'
import { STATUS } from '@/lib/bookings'
import { cn } from '@/lib/utils'

/** The contract's statuses are fixed, so their labels and colours live here (lib/bookings STATUS). */
export function StatusPill({ code, className }: { code?: string | null; className?: string }) {
  const s = code ? STATUS[code] : undefined
  return (
    <span className={cn('inline-flex items-center whitespace-nowrap rounded-full px-2 py-0.5 text-xs font-medium', `tone-${s?.tone ?? 'mute'}`, className)}>
      {s?.label ?? code ?? '-'}
    </span>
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
    // On wide screens the backdrop starts right of the 240px sidebar, so its links and Sign out still work while a panel is open.
    <div className="fixed inset-y-0 right-0 left-0 z-40 flex justify-end bg-black/40 lg:left-[240px]" onClick={onClose}>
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
    if (e.code === 'STALE_VERSION' || e.code === 'INVALID_TRANSITION') return `${offerWords(e.message)} The panel now shows the latest state.`
    return offerWords(e.message)
  }
  return 'Can’t reach the server. Check that the API is running.'
}

export const selectClass = 'flex h-9 w-full rounded-md border border-input bg-card px-3 text-sm focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring'
