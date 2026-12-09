'use client'

import { Search } from 'lucide-react'
import { Input } from './ui/input'
import { cn } from '@/lib/utils'

export type StatusFilter = 'all' | 'active' | 'inactive'

export function ListToolbar({
  query,
  onQuery,
  status,
  onStatus,
  placeholder,
}: {
  query: string
  onQuery: (v: string) => void
  status: StatusFilter
  onStatus: (v: StatusFilter) => void
  placeholder: string
}) {
  return (
    <div className="mb-4 flex flex-wrap items-center gap-3">
      <div className="relative min-w-56 flex-1 sm:max-w-sm">
        <Search className="pointer-events-none absolute left-3 top-1/2 size-4 -translate-y-1/2 text-muted-foreground" />
        <Input
          type="search"
          value={query}
          onChange={(e) => onQuery(e.target.value)}
          placeholder={placeholder}
          aria-label={placeholder}
          className="pl-9"
        />
      </div>
      <div role="radiogroup" aria-label="Status" className="inline-flex rounded-md border bg-card p-0.5">
        {(['all', 'active', 'inactive'] as const).map((s) => (
          <button
            key={s}
            role="radio"
            aria-checked={status === s}
            onClick={() => onStatus(s)}
            className={cn(
              'rounded px-3 py-1 text-sm capitalize text-muted-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring',
              status === s && 'bg-secondary font-medium text-foreground',
            )}
          >
            {s}
          </button>
        ))}
      </div>
    </div>
  )
}

export function matchesStatus(active: boolean | null | undefined, status: StatusFilter) {
  if (status === 'all') return true
  return status === 'active' ? active !== false : active === false
}

// A heading is a label, or [label, classes] to hide that column on small screens (e.g. 'hidden md:table-cell').
export function Table({ head, children }: { head: (string | [string, string])[]; children: React.ReactNode }) {
  return (
    <div className="overflow-x-auto rounded-lg border bg-card">
      <table className="w-full text-left text-sm">
        <thead className="border-b bg-muted/50 text-xs text-muted-foreground">
          <tr>
            {head.map((h) => {
              const [label, cls] = typeof h === 'string' ? [h, ''] : h
              return (
                <th key={label} scope="col" className={`px-4 py-2.5 font-medium ${cls}`}>
                  {label}
                </th>
              )
            })}
          </tr>
        </thead>
        <tbody className="divide-y">{children}</tbody>
      </table>
    </div>
  )
}

export function EmptyRow({ cols, children }: { cols: number; children: React.ReactNode }) {
  return (
    <tr>
      <td colSpan={cols} className="px-4 py-10 text-center text-muted-foreground">
        {children}
      </td>
    </tr>
  )
}
