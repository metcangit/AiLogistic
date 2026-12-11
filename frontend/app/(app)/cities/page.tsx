'use client'

import Link from 'next/link'
import { useMemo, useState } from 'react'
import { Plus } from 'lucide-react'
import { useAuth } from '@/lib/auth'
import { can } from '@/lib/permissions'
import { formatDate } from '@/lib/utils'
import { useBranches, useCities } from '@/hooks/use-locations'
import { ImportButton } from '@/components/import-button'
import { cityImport } from '@/lib/import-specs'
import { PageHeader } from '@/components/app-shell'
import { Button } from '@/components/ui/button'
import { StatusBadge } from '@/components/ui/badge'
import { LoadingRows, QueryError } from '@/components/query-state'
import { EDIT_HEAD, EditCell, EmptyRow, ListToolbar, matchesStatus, Paged, Table, type StatusFilter } from '@/components/list-toolbar'

export default function CitiesPage() {
  const { user } = useAuth()
  const canUpdate = can(user?.role, 'locations:update')
  const cities = useCities()
  const branches = useBranches()
  const [query, setQuery] = useState('')
  const [status, setStatus] = useState<StatusFilter>('all')

  const branchCount = useMemo(() => {
    const m = new Map<string, number>()
    for (const b of branches.data ?? []) if (b.cityCode) m.set(b.cityCode, (m.get(b.cityCode) ?? 0) + 1)
    return m
  }, [branches.data])

  const rows = useMemo(() => {
    const q = query.trim().toLowerCase()
    return (cities.data ?? [])
      .filter((c) => matchesStatus(c.isActive, status))
      .filter((c) => !q || [c.name, c.state, c.country, c.code].some((v) => v?.toLowerCase().includes(q)))
  }, [cities.data, query, status])

  return (
    <>
      <PageHeader
        title="Cities"
        description={cities.data ? `${cities.data.length} ${cities.data.length === 1 ? 'city' : 'cities'} on record` : undefined}
        actions={
          <>
            {can(user?.role, 'locations:create') && <ImportButton spec={cityImport()} />}
            {can(user?.role, 'locations:create') && (
              <Button asChild>
                <Link href="/cities/new">
                  <Plus /> Add city
                </Link>
              </Button>
            )}
          </>
        }
      />
      {cities.isPending ? (
        <LoadingRows />
      ) : cities.isError ? (
        <QueryError error={cities.error} what="view cities" />
      ) : (
        <>
          <ListToolbar query={query} onQuery={setQuery} status={status} onStatus={setStatus} placeholder="Search by name, state or code" />
          <Paged rows={rows} resetKey={[query, status]} noun="cities">{(pageRows) => (
          <Table head={['City', ['Country', 'hidden sm:table-cell'], 'Branches', 'Status', ['Last changed', 'hidden md:table-cell'], ...(canUpdate ? [EDIT_HEAD] : [])]}>
            {rows.length === 0 ? (
              <EmptyRow cols={canUpdate ? 6 : 5}>
                {cities.data.length === 0 ? 'No cities yet. Add the first city to start creating branches.' : 'No cities match this search.'}
              </EmptyRow>
            ) : (
              pageRows.map((c) => (
                <tr key={c.code} className="hover:bg-muted/40">
                  <td className="px-4 py-3">
                    <Link href={`/cities/${c.code}`} className="font-medium text-foreground hover:text-primary hover:underline">
                      {c.name || c.code}
                    </Link>
                    <div className="text-xs text-muted-foreground">{c.state || 'No state'}</div>
                  </td>
                  <td className="hidden px-4 py-3 sm:table-cell">{c.country || '—'}</td>
                  <td className="px-4 py-3 tabular-nums">{branches.data ? (branchCount.get(c.code) ?? 0) : '…'}</td>
                  <td className="px-4 py-3"><StatusBadge active={c.isActive} /></td>
                  <td className="hidden px-4 py-3 text-muted-foreground md:table-cell">{formatDate(c.updatedAt)}</td>
                  {canUpdate && <EditCell href={`/cities/${c.code}`} name={c.name || c.code} />}
                </tr>
              ))
            )}
          </Table>
          )}</Paged>
        </>
      )}
    </>
  )
}
