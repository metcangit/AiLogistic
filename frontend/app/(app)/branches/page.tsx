'use client'

import Link from 'next/link'
import { useMemo, useState } from 'react'
import { Plus } from 'lucide-react'
import { useAuth } from '@/lib/auth'
import { can } from '@/lib/permissions'
import { useBranches, useCities } from '@/hooks/use-locations'
import { ImportButton } from '@/components/import-button'
import { branchImport } from '@/lib/import-specs'
import { PageHeader } from '@/components/app-shell'
import { Button } from '@/components/ui/button'
import { StatusBadge } from '@/components/ui/badge'
import { LoadingRows, QueryError } from '@/components/query-state'
import { EDIT_HEAD, EditCell, EmptyRow, ListPager, ListToolbar, matchesStatus, Table, usePaged, type StatusFilter } from '@/components/list-toolbar'

export default function BranchesPage() {
  const { user } = useAuth()
  const canUpdate = can(user?.role, 'locations:update')
  const branches = useBranches()
  const cities = useCities()
  const [query, setQuery] = useState('')
  const [status, setStatus] = useState<StatusFilter>('all')

  const cityName = useMemo(() => new Map((cities.data ?? []).map((c) => [c.code, c.name || c.code])), [cities.data])

  const rows = useMemo(() => {
    const q = query.trim().toLowerCase()
    return (branches.data ?? [])
      .filter((b) => matchesStatus(b.isActive, status))
      .filter(
        (b) =>
          !q ||
          [b.name, b.code, b.contactName, b.cityCode ? cityName.get(b.cityCode) : null].some((v) =>
            v?.toLowerCase().includes(q),
          ),
      )
  }, [branches.data, query, status, cityName])
  const paged = usePaged(rows, [query, status])

  return (
    <>
      <PageHeader
        title="Branches"
        description={branches.data ? `${branches.data.length} ${branches.data.length === 1 ? 'branch' : 'branches'} on record` : undefined}
        actions={
          <>
            {can(user?.role, 'locations:create') && <ImportButton spec={branchImport(cities.data)} />}
            {can(user?.role, 'locations:create') && (
              <Button asChild>
                <Link href="/branches/new">
                  <Plus /> Add branch
                </Link>
              </Button>
            )}
          </>
        }
      />
      {branches.isPending ? (
        <LoadingRows />
      ) : branches.isError ? (
        <QueryError error={branches.error} what="view branches" />
      ) : (
        <>
          <ListToolbar query={query} onQuery={setQuery} status={status} onStatus={setStatus} placeholder="Search by name, city or contact" />
          <Table head={['Branch', 'City', ['Contact', 'hidden sm:table-cell'], ['Timezone', 'hidden lg:table-cell'], 'Status', ...(canUpdate ? [EDIT_HEAD] : [])]}>
            {rows.length === 0 ? (
              <EmptyRow cols={canUpdate ? 6 : 5}>
                {branches.data.length === 0 ? 'No branches yet.' : 'No branches match this search.'}
              </EmptyRow>
            ) : (
              paged.rows.map((b) => (
                <tr key={b.code} className="hover:bg-muted/40">
                  <td className="px-4 py-3">
                    <Link href={`/branches/${b.code}`} className="font-medium hover:text-primary hover:underline">
                      {b.name || b.code}
                    </Link>
                    <div className="font-mono text-xs text-muted-foreground">{b.code}</div>
                  </td>
                  <td className="px-4 py-3">
                    {b.cityCode ? (
                      <Link href={`/cities/${b.cityCode}`} className="hover:text-primary hover:underline">
                        {cityName.get(b.cityCode) ?? b.cityCode}
                      </Link>
                    ) : (
                      '—'
                    )}
                  </td>
                  <td className="hidden px-4 py-3 sm:table-cell">
                    <div>{b.contactName || '—'}</div>
                    {b.contactPhone && <div className="whitespace-nowrap text-xs text-muted-foreground">{b.contactPhone}</div>}
                  </td>
                  <td className="hidden px-4 py-3 text-muted-foreground lg:table-cell">{b.timezone}</td>
                  <td className="px-4 py-3"><StatusBadge active={b.isActive} /></td>
                  {canUpdate && <EditCell href={`/branches/${b.code}`} name={b.name || b.code} />}
                </tr>
              ))
            )}
          </Table>
          <ListPager paged={paged} noun="branches" />
        </>
      )}
    </>
  )
}
