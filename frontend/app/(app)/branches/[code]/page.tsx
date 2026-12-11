'use client'

import Link from 'next/link'
import { useParams } from 'next/navigation'
import { useEditParam } from '@/lib/use-edit-param'
import { useState } from 'react'
import { Pencil } from 'lucide-react'
import { useAuth } from '@/lib/auth'
import { can } from '@/lib/permissions'
import { useBranch, useCities, useUpdateBranch } from '@/hooks/use-locations'
import { PageHeader } from '@/components/app-shell'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { StatusBadge } from '@/components/ui/badge'
import { Alert } from '@/components/ui/alert'
import { LoadingRows, QueryError } from '@/components/query-state'
import { BranchForm } from '@/components/branch-form'
import { AuditCard, DetailList } from '@/components/detail'

export default function BranchPage() {
  const { code } = useParams<{ code: string }>()
  const { user } = useAuth()
  const branch = useBranch(code)
  const cities = useCities()
  const update = useUpdateBranch(code)
  const [editing, setEditing] = useState(false)
  const [saved, setSaved] = useState(false)
  const canEdit = can(user?.role, 'locations:update')
  useEditParam(canEdit && !!branch.data, () => setEditing(true))

  if (branch.isPending) return <LoadingRows rows={4} />
  if (branch.isError) {
    return (
      <>
        <PageHeader title="Branch" back={{ href: '/branches', label: 'Branches' }} />
        <QueryError error={branch.error} what="view this branch" />
      </>
    )
  }

  const b = branch.data
  const city = cities.data?.find((c) => c.code === b.cityCode)

  return (
    <>
      <PageHeader
        title={<span className="flex items-center gap-3">{b.name || b.code} <StatusBadge active={b.isActive} /></span>}
        description={city ? [city.name, city.state].filter(Boolean).join(', ') : undefined}
        back={{ href: '/branches', label: 'Branches' }}
        actions={
          canEdit && !editing && (
            <Button variant="outline" disabled={!cities.data} onClick={() => { setEditing(true); setSaved(false) }}>
              <Pencil /> Edit branch
            </Button>
          )
        }
      />
      <div className="grid gap-6 lg:grid-cols-[1fr_280px]">
        <div className="grid h-fit gap-4">
          {saved && <Alert tone="info">Branch saved.</Alert>}
          {city?.isActive === false && !editing && (
            <Alert tone="info">This branch’s city is inactive. To change other details, move the branch to an active city or mark it inactive.</Alert>
          )}
          <Card>
            <CardContent>
              {editing && cities.data ? (
                <BranchForm
                  branch={b}
                  cities={cities.data}
                  submitLabel="Save branch"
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
                    ['Name', b.name],
                    [
                      'City',
                      b.cityCode ? (
                        <Link href={`/cities/${b.cityCode}`} className="text-primary hover:underline">
                          {city?.name || b.cityCode}
                        </Link>
                      ) : null,
                    ],
                    ['Timezone', b.timezone],
                    ['Status', b.isActive === false ? 'Inactive' : 'Active'],
                    ['Contact name', b.contactName],
                    ['Contact phone', b.contactPhone ? <a href={`tel:${b.contactPhone}`} className="hover:underline">{b.contactPhone}</a> : null],
                    ['Contact email', b.contactEmail ? <a href={`mailto:${b.contactEmail}`} className="hover:underline">{b.contactEmail}</a> : null],
                    ['Location', b.latitude != null && b.longitude != null ? (
                      <a href={`https://www.google.com/maps?q=${b.latitude},${b.longitude}`} target="_blank" rel="noreferrer" className="text-primary hover:underline">
                        {b.latitude}, {b.longitude}
                      </a>
                    ) : null],
                  ]}
                />
              )}
            </CardContent>
          </Card>
        </div>
        <AuditCard record={b} />
      </div>
    </>
  )
}
