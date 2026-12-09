'use client'

import Link from 'next/link'
import { Suspense, useMemo } from 'react'
import { useRouter, useSearchParams } from 'next/navigation'
import { Plus } from 'lucide-react'
import { useAuth } from '@/lib/auth'
import { can, ROLE_LABEL } from '@/lib/permissions'
import { useBranches } from '@/hooks/use-locations'
import { PAGE_SIZE, useUserPage } from '@/hooks/use-users'
import { NoAccess, PageHeader } from '@/components/app-shell'
import { Button } from '@/components/ui/button'
import { StatusBadge } from '@/components/ui/badge'
import { LoadingRows, QueryError } from '@/components/query-state'
import { EmptyRow, Table } from '@/components/list-toolbar'

function UserList() {
  const router = useRouter()
  const page = Math.max(1, Number(useSearchParams().get('page')) || 1)
  const users = useUserPage((page - 1) * PAGE_SIZE)
  const branches = useBranches()
  const branchName = useMemo(() => new Map((branches.data ?? []).map((b) => [b.code, b.name || b.code])), [branches.data])

  if (users.isPending) return <LoadingRows />
  if (users.isError) return <QueryError error={users.error} what="view users" />

  const { total } = users.data
  const pages = Math.max(1, Math.ceil(total / PAGE_SIZE))
  const go = (p: number) => router.push(p === 1 ? '/users' : `/users?page=${p}`)

  return (
    <>
      <Table head={['User', ['Email', 'hidden md:table-cell'], 'Role', ['Home branch', 'hidden sm:table-cell'], 'Status']}>
        {users.data.users.length === 0 ? (
          <EmptyRow cols={5}>{total === 0 ? 'No users yet.' : 'This page is empty.'}</EmptyRow>
        ) : (
          users.data.users.map((u) => (
            <tr key={u.code} className="hover:bg-muted/40">
              <td className="px-4 py-3">
                <Link href={`/users/${u.code}`} className="font-medium hover:text-primary hover:underline">
                  {u.full_name || u.username}
                </Link>
                <div className="text-xs text-muted-foreground">@{u.username}</div>
                <div className="text-xs text-muted-foreground md:hidden">{u.email.replace('@', '@\u200b') /* lets a long address wrap after the @ */}</div>
              </td>
              <td className="hidden px-4 py-3 md:table-cell">{u.email}</td>
              <td className="px-4 py-3">{ROLE_LABEL[u.role] ?? u.role}{u.userType === 'FIELD_EXECUTIVE' && <div className="text-xs text-muted-foreground">Field executive</div>}</td>
              <td className="hidden px-4 py-3 sm:table-cell">{u.branchCode ? (branchName.get(u.branchCode) ?? u.branchCode) : '—'}</td>
              <td className="px-4 py-3"><StatusBadge active={u.is_active} /></td>
            </tr>
          ))
        )}
      </Table>
      {pages > 1 && (
        <nav className="mt-4 flex items-center justify-between text-sm" aria-label="Pages">
          <span className="text-muted-foreground">
            {(page - 1) * PAGE_SIZE + 1}–{Math.min(page * PAGE_SIZE, total)} of {total}
          </span>
          <span className="flex gap-2">
            <Button size="sm" variant="outline" disabled={page <= 1} onClick={() => go(page - 1)}>Previous</Button>
            <Button size="sm" variant="outline" disabled={page >= pages} onClick={() => go(page + 1)}>Next</Button>
          </span>
        </nav>
      )}
    </>
  )
}

export default function UsersPage() {
  const { user } = useAuth()
  return (
    <>
      <PageHeader
        title="Users"
        description="People who can sign in, their role, type and branches."
        actions={
          can(user?.role, 'users:create') && (
            <Button asChild>
              <Link href="/users/new"><Plus /> Add user</Link>
            </Button>
          )
        }
      />
      {can(user?.role, 'users:read') ? (
        <Suspense>
          <UserList />
        </Suspense>
      ) : (
        <NoAccess what="view users" />
      )}
    </>
  )
}
