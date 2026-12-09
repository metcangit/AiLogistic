'use client'

import { Suspense } from 'react'
import { useRouter, useSearchParams } from 'next/navigation'
import { useAuth } from '@/lib/auth'
import { can } from '@/lib/permissions'
import { useCities, useCreateBranch } from '@/hooks/use-locations'
import { NoAccess, PageHeader } from '@/components/app-shell'
import { Card, CardContent } from '@/components/ui/card'
import { BranchForm } from '@/components/branch-form'
import { LoadingRows, QueryError } from '@/components/query-state'

function NewBranch() {
  const router = useRouter()
  const city = useSearchParams().get('city') ?? ''
  const cities = useCities()
  const create = useCreateBranch()

  // A city added moments ago may not be in a cached list yet: wait for the fresh one.
  const waiting = cities.isPending || (!!city && cities.isFetching && !cities.data?.some((c) => c.code === city))
  if (waiting) return <LoadingRows rows={4} />
  if (cities.isError) return <QueryError error={cities.error} what="view cities" />

  return (
    <Card className="max-w-2xl">
      <CardContent>
        <BranchForm
          key={city}
          defaultCity={city}
          cities={cities.data}
          submitLabel="Add branch"
          onSubmit={async (input) => {
            const branch = await create.mutateAsync(input)
            router.replace(`/branches/${branch.code}`)
          }}
          onCancel={() => router.back()}
        />
      </CardContent>
    </Card>
  )
}

export default function NewBranchPage() {
  const { user } = useAuth()
  return (
    <>
      <PageHeader title="Add branch" back={{ href: '/branches', label: 'Branches' }} />
      {!can(user?.role, 'locations:create') ? (
        <NoAccess what="add branches" />
      ) : (
        <Suspense>
          <NewBranch />
        </Suspense>
      )}
    </>
  )
}
