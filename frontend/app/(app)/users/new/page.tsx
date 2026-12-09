'use client'

import { Suspense } from 'react'
import { useRouter, useSearchParams } from 'next/navigation'
import { useAuth } from '@/lib/auth'
import { can } from '@/lib/permissions'
import type { CreateUserInput, Role } from '@/lib/types'
import { ROLES } from '@/lib/permissions'
import { useCreateUser } from '@/hooks/use-users'
import { NoAccess, PageHeader } from '@/components/app-shell'
import { Card, CardContent } from '@/components/ui/card'
import { UserForm } from '@/components/user-form'

export default function NewUserPage() {
  return <Suspense><NewUser /></Suspense>
}

function NewUser() {
  const { user } = useAuth()
  const router = useRouter()
  const create = useCreateUser()
  // ?role=driver&carrier=CAR-000001 comes from "Add driver account" on a carrier page.
  const sp = useSearchParams()
  const role = ROLES.find((r) => r === sp.get('role')) as Role | undefined
  const initial = { role, carrierCode: sp.get('carrier') ?? undefined }

  return (
    <>
      <PageHeader
        title="Add user"
        description="After adding the user, assign their city and branches on the next page."
        back={{ href: '/users', label: 'Users' }}
      />
      {!user || !can(user.role, 'users:create') ? (
        <NoAccess what="add users" />
      ) : (
        <Card className="max-w-2xl">
          <CardContent>
            <UserForm
              initial={initial}
              actorRole={user.role}
              submitLabel="Add user"
              onSubmit={async (input) => {
                const created = await create.mutateAsync(input as CreateUserInput)
                router.replace(`/users/${created.code}`)
              }}
              onCancel={() => router.push('/users')}
            />
          </CardContent>
        </Card>
      )}
    </>
  )
}
