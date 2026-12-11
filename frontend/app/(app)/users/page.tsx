'use client'

import Link from 'next/link'
import { Suspense, useMemo } from 'react'
import { useSearchParams } from 'next/navigation'
import { pushQuery } from '@/lib/url'
import { Plus } from 'lucide-react'
import { useAuth } from '@/lib/auth'
import { can, ROLE_LABEL } from '@/lib/permissions'
import { useBranches } from '@/hooks/use-locations'
import { PAGE_SIZE, useUserPage } from '@/hooks/use-users'
import { NoAccess, PageHeader } from '@/components/app-shell'
import { Button } from '@/components/ui/button'
import { StatusBadge } from '@/components/ui/badge'
import { LoadingRows, QueryError } from '@/components/query-state'
import { EDIT_HEAD, EditCell, EmptyRow, Table } from '@/components/list-toolbar'
import { ImportButton } from '@/components/import-button'
import { userImport } from '@/lib/import-specs'
import { useCarriers } from '@/hooks/use-fleet'

function UserList() {
  const { user: me } = useAuth()
  const canUpdate = can(me?.role, 'users:update')
  const page = Math.max(1, Number(useSearchParams().get('page')) || 1)
  const users = useUserPage((page - 1) * PAGE_SIZE)
  const branches = useBranches()
  const branchName = useMemo(() => new Map((branches.data ?? []).map((b) => [b.code, b.name || b.code])), [branches.data])

  if (users.isPending) return <LoadingRows />
  if (users.isError) return <QueryError error={users.error} what="view users" />

  const { total } = users.data
  const pages = Math.max(1, Math.ceil(total / PAGE_SIZE))
  const go = (p: number) => pushQuery('/users', new URLSearchParams(p === 1 ? '' : `page=${p}`))

  return (
    <>
      <Table head={['User', ['Email', 'hidden md:table-cell'], 'Role', ['Home branch', 'hidden sm:table-cell'], 'Status', ...(canUpdate ? [EDIT_HEAD] : [])]}>
        {users.data.users.length === 0 ? (
          <EmptyRow cols={canUpdate ? 6 : 5}>{total === 0 ? 'No users yet.' : 'This page is empty.'}</EmptyRow>
        ) : (
          users.data.users.map((u) => (
            <tr key={u.code} className="hover:bg-muted/40">
              <td className="px-4 py-3">
                <Link href={`/users/${u.code}`} className="font-medium hover:text-primary hover:underline">
                  {u.fullName || u.username}
                </Link>
                <div className="text-xs text-muted-foreground">@{u.username}</div>
                <div className="text-xs text-muted-foreground md:hidden">{u.email.replace('@', '@\u200b') /* lets a long address wrap after the @ */}</div>
              </td>
              <td className="hidden px-4 py-3 md:table-cell">{u.email}</td>
              <td className="px-4 py-3">{ROLE_LABEL[u.role] ?? u.role}{u.userType === 'FIELD_EXECUTIVE' && <div className="text-xs text-muted-foreground">Field executive</div>}</td>
              <td className="hidden px-4 py-3 sm:table-cell">{u.branchCode ? (branchName.get(u.branchCode) ?? u.branchCode) : '—'}</td>
              <td className="px-4 py-3"><StatusBadge active={u.isActive} /></td>
              {/* Only admins can change admins. */}
              {canUpdate && (u.role !== 'admin' || me?.role === 'admin' ? <EditCell href={`/users/${u.code}`} name={u.fullName || u.username} /> : <td className="hidden sm:table-cell" />)}
            </tr>
          ))
        )}
      </Table>
      <nav className="mt-4 flex flex-wrap items-center justify-between gap-2 text-sm" aria-label="Pages">
        <span className="text-muted-foreground">
          {total === 0 ? '0 users' : `${(page - 1) * PAGE_SIZE + 1}–${Math.min(page * PAGE_SIZE, total)} of ${total} users`}
        </span>
        <span className="flex items-center gap-2">
          <span className="text-muted-foreground">Page {page} of {pages}</span>
          <Button size="sm" variant="outline" disabled={page <= 1} onClick={() => go(page - 1)}>Previous</Button>
          <Button size="sm" variant="outline" disabled={page >= pages} onClick={() => go(page + 1)}>Next</Button>
        </span>
      </nav>
    </>
  )
}

export default function UsersPage() {
  const { user } = useAuth()
  const branches = useBranches()
  const carriers = useCarriers(can(user?.role, 'carriers:read'))
  return (
    <>
      <PageHeader
        title="Users"
        description="People who can sign in, their role, type and branches."
        actions={
          <>
            {can(user?.role, 'users:create') && <ImportButton spec={userImport(user?.role, branches.data, carriers.data)} />}
            {can(user?.role, 'users:create') && (
              <Button asChild>
                <Link href="/users/new"><Plus /> Add user</Link>
              </Button>
            )}
          </>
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
