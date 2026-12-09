'use client'

import { useRouter } from 'next/navigation'
import { useAuth } from '@/lib/auth'
import { can } from '@/lib/permissions'
import { useCreateCity } from '@/hooks/use-locations'
import { NoAccess, PageHeader } from '@/components/app-shell'
import { Card, CardContent } from '@/components/ui/card'
import { CityForm } from '@/components/city-form'

export default function NewCityPage() {
  const { user } = useAuth()
  const router = useRouter()
  const create = useCreateCity()

  return (
    <>
      <PageHeader title="Add city" back={{ href: '/cities', label: 'Cities' }} />
      {!can(user?.role, 'locations:create') ? (
        <NoAccess what="add cities" />
      ) : (
        <Card className="max-w-2xl">
          <CardContent>
            <CityForm
              submitLabel="Add city"
              onSubmit={async (input) => {
                const city = await create.mutateAsync(input)
                router.replace(`/cities/${city.code}`)
              }}
              onCancel={() => router.push('/cities')}
            />
          </CardContent>
        </Card>
      )}
    </>
  )
}
