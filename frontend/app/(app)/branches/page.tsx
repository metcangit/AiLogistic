'use client'

import Link from 'next/link'
import { useMemo, useState } from 'react'
import { Plus } from 'lucide-react'
import { useAuth } from '@/lib/auth'
import { can } from '@/lib/permissions'
import { useBranches, useCities } from '@/hooks/use-locations'
import { PageHeader } from '@/components/app-shell'
import { Button } from '@/components/ui/button'
import { StatusBadge } from '@/components/ui/badge'
import { LoadingRows, QueryError } from '@/components/query-state'
import { EmptyRow, ListToolbar, matchesStatus, Table, type StatusFilter } from '@/components/list-toolbar'

export default function BranchesPage() {
  const { user } = useAuth()
  const branches = useBranches()
  const cities = useCities()
  const [query, setQuery] = useState('')
  const [status, setStatus] = useState<StatusFilter>('all')

  const cityName = useMemo(() => new Map((cities.data ?? []).map((c) => [c.code, c.name || c.code])), [cities.data])

  const rows = useMemo(() => {
    const q = query.trim().toLowerCase()
    return (branches.data ?? [])
      .filter((b) => matchesStatus(b.is_active, status))
      .filter(
        (b) =>
          !q ||
          [b.name, b.code, b.contact_name, b.city_code ? cityName.get(b.city_code) : null].some((v) =>
            v?.toLowerCase().includes(q),
          ),
      )
  }, [branches.data, query, status, cityName])

  return (
    <>
      <PageHeader
        title="Branches"
        description={branches.data ? `${branches.data.length} ${branches.data.length === 1 ? 'branch' : 'branches'} on record` : undefined}
        actions={
          can(user?.role, 'locations:create') && (
            <Button asChild>
              <Link href="/branches/new">
                <Plus /> Add branch
              </Link>
            </Button>
          )
        }
      />
      {branches.isPending ? (
        <LoadingRows />
      ) : branches.isError ? (
        <QueryError error={branches.error} what="view branches" />
      ) : (
        <>
          <ListToolbar query={query} onQuery={setQuery} status={status} onStatus={setStatus} placeholder="Search by name, city or contact" />
          <Table head={['Branch', 'City', ['Contact', 'hidden sm:table-cell'], ['Timezone', 'hidden lg:table-cell'], 'Status']}>
            {rows.length === 0 ? (
              <EmptyRow cols={5}>
                {branches.data.length === 0 ? 'No branches yet.' : 'No branches match this search.'}
              </EmptyRow>
            ) : (
              rows.map((b) => (
                <tr key={b.code} className="hover:bg-muted/40">
                  <td className="px-4 py-3">
                    <Link href={`/branches/${b.code}`} className="font-medium hover:text-primary hover:underline">
                      {b.name || b.code}
                    </Link>
                    <div className="font-mono text-xs text-muted-foreground">{b.code}</div>
                  </td>
                  <td className="px-4 py-3">
                    {b.city_code ? (
                      <Link href={`/cities/${b.city_code}`} className="hover:text-primary hover:underline">
                        {cityName.get(b.city_code) ?? b.city_code}
                      </Link>
                    ) : (
                      '—'
                    )}
                  </td>
                  <td className="hidden px-4 py-3 sm:table-cell">
                    <div>{b.contact_name || '—'}</div>
                    {b.contact_phone && <div className="whitespace-nowrap text-xs text-muted-foreground">{b.contact_phone}</div>}
                  </td>
                  <td className="hidden px-4 py-3 text-muted-foreground lg:table-cell">{b.timezone}</td>
                  <td className="px-4 py-3"><StatusBadge active={b.is_active} /></td>
                </tr>
              ))
            )}
          </Table>
        </>
      )}
    </>
  )
}
