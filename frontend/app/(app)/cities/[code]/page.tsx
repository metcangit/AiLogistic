'use client'

import { Paged } from '@/components/list-toolbar'
import Link from 'next/link'
import { useParams } from 'next/navigation'
import { useEditParam } from '@/lib/use-edit-param'
import { useState } from 'react'
import { Pencil } from 'lucide-react'
import { useAuth } from '@/lib/auth'
import { can } from '@/lib/permissions'
import { useBranches, useCity, useUpdateCity } from '@/hooks/use-locations'
import { PageHeader } from '@/components/app-shell'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { StatusBadge } from '@/components/ui/badge'
import { Alert } from '@/components/ui/alert'
import { LoadingRows, QueryError } from '@/components/query-state'
import { CityForm } from '@/components/city-form'
import { AuditCard, DetailList } from '@/components/detail'

export default function CityPage() {
  const { code } = useParams<{ code: string }>()
  const { user } = useAuth()
  const city = useCity(code)
  const branches = useBranches()
  const update = useUpdateCity(code)
  const [editing, setEditing] = useState(false)
  const [saved, setSaved] = useState(false)
  const canEdit = can(user?.role, 'locations:update')
  useEditParam(canEdit && !!city.data, () => setEditing(true))

  if (city.isPending) return <LoadingRows rows={4} />
  if (city.isError) {
    return (
      <>
        <PageHeader title="City" back={{ href: '/cities', label: 'Cities' }} />
        <QueryError error={city.error} what="view this city" />
      </>
    )
  }

  const c = city.data
  const inCity = (branches.data ?? []).filter((b) => b.cityCode === c.code)

  return (
    <>
      <PageHeader
        title={<span className="flex items-center gap-3">{c.name || c.code} <StatusBadge active={c.isActive} /></span>}
        description={[c.state, c.country].filter(Boolean).join(', ') || undefined}
        back={{ href: '/cities', label: 'Cities' }}
        actions={
          canEdit && !editing && (
            <Button variant="outline" onClick={() => { setEditing(true); setSaved(false) }}>
              <Pencil /> Edit city
            </Button>
          )
        }
      />
      <div className="grid gap-6 lg:grid-cols-[1fr_280px]">
        <div className="grid h-fit gap-6">
          {saved && <Alert tone="info">City saved.</Alert>}
          <Card>
            <CardContent>
              {editing ? (
                <CityForm
                  city={c}
                  submitLabel="Save city"
                  onSubmit={async (input) => {
                    await update.mutateAsync(input)
                    setEditing(false)
                    setSaved(true)
                  }}
                  onCancel={() => setEditing(false)}
                />
              ) : (
                <DetailList
                  items={[
                    ['Name', c.name],
                    ['State', c.state],
                    ['Country', c.country],
                    ['Status', c.isActive === false ? 'Inactive' : 'Active'],
                  ]}
                />
              )}
            </CardContent>
          </Card>
          <Card>
            <CardContent className="grid gap-3">
              <div className="flex items-center justify-between">
                <h2 className="text-sm font-semibold">Branches in this city</h2>
                {can(user?.role, 'locations:create') && c.isActive !== false && (
                  <Button asChild size="sm" variant="outline">
                    <Link href={`/branches/new?city=${c.code}`}>Add branch</Link>
                  </Button>
                )}
              </div>
              {branches.isPending ? (
                <p className="text-sm text-muted-foreground">Loading branches…</p>
              ) : inCity.length === 0 ? (
                <p className="text-sm text-muted-foreground">No branches in this city yet.</p>
              ) : (
                <Paged rows={inCity} size={10} hideSingle noun="branches">{(pageBranches) => (
                <ul className="divide-y">
                  {pageBranches.map((b) => (
                    <li key={b.code} className="flex items-center justify-between py-2.5">
                      <Link href={`/branches/${b.code}`} className="text-sm font-medium hover:text-primary hover:underline">
                        {b.name || b.code}
                      </Link>
                      <StatusBadge active={b.isActive} />
                    </li>
                  ))}
                </ul>
                )}</Paged>
              )}
            </CardContent>
          </Card>
        </div>
        <AuditCard record={c} />
      </div>
    </>
  )
}
