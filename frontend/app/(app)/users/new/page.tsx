'use client'

import { useRouter } from 'next/navigation'
import { useAuth } from '@/lib/auth'
import { can } from '@/lib/permissions'
import type { CreateUserInput } from '@/lib/types'
import { useCreateUser } from '@/hooks/use-users'
import { NoAccess, PageHeader } from '@/components/app-shell'
import { Card, CardContent } from '@/components/ui/card'
import { UserForm } from '@/components/user-form'

export default function NewUserPage() {
  const { user } = useAuth()
  const router = useRouter()
  const create = useCreateUser()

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
