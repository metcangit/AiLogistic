'use client'

import Link from 'next/link'
import { useEffect, useState } from 'react'
import { Pencil, Search } from 'lucide-react'
import { Button } from './ui/button'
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

/** The last column of a list: opens the row's page with its edit form already open. */
export function EditCell({ href, name }: { href: string; name: string }) {
  return (
    // Hidden on phones, where the name already opens the page and its Edit button.
    <td className="hidden whitespace-nowrap px-4 py-2 text-right sm:table-cell">
      <Button asChild size="sm" variant="ghost">
        <Link href={`${href}?edit=1`} aria-label={`Edit ${name}`}><Pencil /> Edit</Link>
      </Button>
    </td>
  )
}

/** Heading for the Edit column (no visible label). */
export const EDIT_HEAD: [string, string] = ['', 'hidden w-px sm:table-cell']

export const LIST_PAGE_SIZE = 20

/** One page of a list held in the browser. Goes back to page 1 when `resetKey` changes (a new search or filter). */
export function usePaged<T>(rows: T[], resetKey: unknown, size = LIST_PAGE_SIZE) {
  const [page, setPage] = useState(1)
  const key = JSON.stringify(resetKey)
  useEffect(() => setPage(1), [key])
  const pages = Math.max(1, Math.ceil(rows.length / size))
  const current = Math.min(page, pages)
  return { page: current, pages, size, total: rows.length, rows: rows.slice((current - 1) * size, current * size), setPage }
}

/** "21–40 of 57" with Previous and Next. Full-page tables always show it, so the count is visible even on one page;
 * short lists inside panels and cards pass `hideSingle` and show it only when there is more than one page. */
export function ListPager({ paged, noun, hideSingle }: { paged: ReturnType<typeof usePaged>; noun?: string; hideSingle?: boolean }) {
  const { page, pages, size, total, setPage } = paged
  if (hideSingle && pages <= 1) return null
  return (
    <nav className="mt-4 flex flex-wrap items-center justify-between gap-2 text-sm" aria-label="Pages">
      <span className="text-muted-foreground">
        {total === 0 ? `0${noun ? ` ${noun}` : ''}` : `${(page - 1) * size + 1}–${Math.min(page * size, total)} of ${total}${noun ? ` ${noun}` : ''}`}
      </span>
      <span className="flex items-center gap-2">
        <span className="text-muted-foreground">Page {page} of {pages}</span>
        <Button size="sm" variant="outline" disabled={page <= 1} onClick={() => setPage(page - 1)}>Previous</Button>
        <Button size="sm" variant="outline" disabled={page >= pages} onClick={() => setPage(page + 1)}>Next</Button>
      </span>
    </nav>
  )
}

/** Shows one page of `rows` (render them with the function) and the pager under them. */
export function Paged<T>({ rows, resetKey, noun, size, hideSingle, children }: {
  rows: T[]; resetKey?: unknown; noun?: string; size?: number; hideSingle?: boolean; children: (pageRows: T[]) => React.ReactNode
}) {
  const paged = usePaged(rows, resetKey ?? null, size)
  return <>{children(paged.rows)}<ListPager paged={paged as ReturnType<typeof usePaged>} noun={noun} hideSingle={hideSingle} /></>
}
