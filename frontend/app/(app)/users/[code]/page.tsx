'use client'

import Link from 'next/link'
import { useParams } from 'next/navigation'
import { useState } from 'react'
import { Loader2, Pencil } from 'lucide-react'
import { useAuth } from '@/lib/auth'
import { can, ROLE_LABEL } from '@/lib/permissions'
import type { ManagedUser, UpdateUserInput } from '@/lib/types'
import { useBranches, useCities } from '@/hooks/use-locations'
import {
  useAssignBranch, useAssignCity, useRemoveBranch, useSetDefaultBranch, useUpdateUser, useUser, useUserBranches,
} from '@/hooks/use-users'
import { PageHeader } from '@/components/app-shell'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { Badge, StatusBadge } from '@/components/ui/badge'
import { Alert } from '@/components/ui/alert'
import { LoadingRows, QueryError, saveErrorMessage } from '@/components/query-state'
import { UserForm } from '@/components/user-form'
import { useCarriers } from '@/hooks/use-fleet'
import { AuditCard, DetailList } from '@/components/detail'

const selectClass =
  'flex h-9 w-full rounded-md border border-input bg-card px-3 text-sm focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring'

export default function UserPage() {
  const { code } = useParams<{ code: string }>()
  const { user: me } = useAuth()
  const target = useUser(code)
  const update = useUpdateUser(code)
  const carriers = useCarriers(can(me?.role, 'carriers:read'))
  const [editing, setEditing] = useState(false)
  const [saved, setSaved] = useState(false)

  if (target.isPending) return <LoadingRows rows={4} />
  if (target.isError) {
    return (
      <>
        <PageHeader title="User" back={{ href: '/users', label: 'Users' }} />
        <QueryError error={target.error} what="view this user" />
      </>
    )
  }

  const u = target.data
  const isSelf = me?.code === u.code
  const carrierName = (c: string) => carriers.data?.find((x) => x.code === c)?.name ?? c
  // Only admins can change admins (users/policy.go).
  const canEdit = !!me && can(me.role, 'users:update') && (u.role !== 'admin' || me.role === 'admin')

  return (
    <>
      <PageHeader
        title={<span className="flex items-center gap-3">{u.full_name || u.username} <StatusBadge active={u.is_active} /></span>}
        description={`@${u.username} · ${ROLE_LABEL[u.role] ?? u.role}`}
        back={{ href: '/users', label: 'Users' }}
        actions={
          canEdit && !editing && (
            <Button variant="outline" onClick={() => { setEditing(true); setSaved(false) }}>
              <Pencil /> Edit user
            </Button>
          )
        }
      />
      <div className="grid gap-6 lg:grid-cols-[1fr_280px]">
        <div className="grid h-fit gap-6">
          {saved && <Alert tone="info">User saved.</Alert>}
          {!canEdit && me && can(me.role, 'users:update') && u.role === 'admin' && (
            <Alert tone="info">Only an administrator can change another administrator.</Alert>
          )}
          <Card>
            <CardContent>
              {editing && me ? (
                <UserForm
                  user={u}
                  actorRole={me.role}
                  isSelf={isSelf}
                  submitLabel="Save user"
                  onSubmit={async (input) => {
                    await update.mutateAsync(input as UpdateUserInput)
                    setEditing(false)
                    setSaved(true)
                  }}
                  onCancel={() => setEditing(false)}
                />
              ) : (
                <DetailList
                  items={[
                    ['Full name', u.full_name],
                    ['Username', u.username],
                    ['Email', u.email],
                    ['Role', ROLE_LABEL[u.role] ?? u.role],
                    ...(u.role === 'vendor' || (u.role === 'driver' && u.carrierCode)
                      ? [['Carrier', u.carrierCode ? <Link key="c" href={`/carriers/${u.carrierCode}`} className="text-primary hover:underline">{carrierName(u.carrierCode)}</Link> : '—'] as [string, React.ReactNode]]
                      : []),
                    ['Status', u.is_active ? 'Active' : 'Inactive'],
                  ]}
                />
              )}
            </CardContent>
          </Card>
          <CityCard user={u} canEdit={canEdit} />
          <BranchesCard user={u} canEdit={canEdit && can(me?.role, 'userbranches:update')} />
        </div>
        <AuditCard record={u} />
      </div>
    </>
  )
}

function CityCard({ user, canEdit }: { user: ManagedUser; canEdit: boolean }) {
  const cities = useCities()
  const assign = useAssignCity(user.code)
  const [choice, setChoice] = useState(user.city_code ?? '')
  const current = cities.data?.find((c) => c.code === user.city_code)
  const options = (cities.data ?? []).filter((c) => c.is_active !== false)

  return (
    <Card>
      <CardContent className="grid gap-3">
        <div className="grid gap-1">
          <h2 className="text-sm font-semibold">City</h2>
          <p className="text-sm text-muted-foreground">
            {user.city_code ? (
              <>Assigned to <Link className="text-primary hover:underline" href={`/cities/${user.city_code}`}>{current?.name ?? user.city_code}</Link>.</>
            ) : (
              'No city assigned.'
            )}
          </p>
        </div>
        {canEdit && user.is_active && (
          <form
            className="flex flex-wrap items-end gap-2"
            onSubmit={(e) => {
              e.preventDefault()
              if (choice) assign.mutate(choice)
            }}
          >
            <label className="grid min-w-56 flex-1 gap-1.5">
              <span className="sr-only">City</span>
              <select className={selectClass} value={choice} onChange={(e) => setChoice(e.target.value)}>
                <option value="">Choose a city</option>
                {options.map((c) => (
                  <option key={c.code} value={c.code}>{[c.name ?? c.code, c.state].filter(Boolean).join(', ')}</option>
                ))}
              </select>
            </label>
            <Button type="submit" variant="outline" disabled={!choice || choice === user.city_code || assign.isPending}>
              {assign.isPending && <Loader2 className="animate-spin" />}
              {user.city_code ? 'Change city' : 'Assign city'}
            </Button>
          </form>
        )}
        {assign.isError && <Alert>{saveErrorMessage(assign.error)}</Alert>}
      </CardContent>
    </Card>
  )
}

function BranchesCard({ user, canEdit }: { user: ManagedUser; canEdit: boolean }) {
  const assigned = useUserBranches(user.code)
  const all = useBranches()
  const add = useAssignBranch(user.code)
  const setDefault = useSetDefaultBranch(user.code)
  const remove = useRemoveBranch(user.code)
  const [choice, setChoice] = useState('')
  const [makeDefault, setMakeDefault] = useState(false)

  const have = new Set((assigned.data ?? []).map((b) => b.branchCode))
  // Suggest branches in the user's city first; others still work if the API allows them.
  const options = (all.data ?? [])
    .filter((b) => b.is_active !== false && !have.has(b.code))
    .sort((a, b) => Number(b.city_code === user.city_code) - Number(a.city_code === user.city_code) || (a.name ?? '').localeCompare(b.name ?? ''))
  const error = add.error ?? setDefault.error ?? remove.error
  const busy = add.isPending || setDefault.isPending || remove.isPending

  return (
    <Card>
      <CardContent className="grid gap-3">
        <div className="grid gap-1">
          <h2 className="text-sm font-semibold">Branches</h2>
          <p className="text-sm text-muted-foreground">
            The user works in these branches. Their default branch is used when they sign in.
            {canEdit && ' Managers can only change people who share at least one branch with them.'}
          </p>
        </div>
        {error && <Alert>{saveErrorMessage(error)}</Alert>}
        {assigned.isPending ? (
          <LoadingRows rows={2} />
        ) : assigned.isError ? (
          <QueryError error={assigned.error} what="view this user’s branches" />
        ) : assigned.data.length === 0 ? (
          <p className="text-sm text-muted-foreground">No branches assigned.</p>
        ) : (
          <ul className="divide-y">
            {assigned.data.map((b) => (
              <li key={b.branchCode} className="flex flex-wrap items-center justify-between gap-2 py-2.5">
                <span className="grid">
                  <Link href={`/branches/${b.branchCode}`} className="text-sm font-medium hover:text-primary hover:underline">
                    {b.name || b.branchCode}
                  </Link>
                  <span className="text-xs text-muted-foreground">{[b.city, b.timezone].filter(Boolean).join(' · ')}</span>
                </span>
                <span className="flex items-center gap-2">
                  {b.isDefault && <Badge>Default</Badge>}
                  {canEdit && !b.isDefault && (
                    <Button size="sm" variant="ghost" disabled={busy} onClick={() => setDefault.mutate(b.branchCode)}>
                      Make default
                    </Button>
                  )}
                  {canEdit && (
                    <Button size="sm" variant="ghost" className="text-destructive" disabled={busy} onClick={() => remove.mutate(b.branchCode)}>
                      Remove
                    </Button>
                  )}
                </span>
              </li>
            ))}
          </ul>
        )}
        {canEdit && user.is_active && (
          <form
            className="grid gap-2 border-t pt-3"
            onSubmit={(e) => {
              e.preventDefault()
              if (!choice) return
              add.mutate({ branchCode: choice, isDefault: makeDefault }, { onSuccess: () => { setChoice(''); setMakeDefault(false) } })
            }}
          >
            <div className="flex flex-wrap items-end gap-2">
              <label className="grid min-w-56 flex-1 gap-1.5">
                <span className="sr-only">Branch to add</span>
                <select className={selectClass} value={choice} onChange={(e) => setChoice(e.target.value)}>
                  <option value="">Choose a branch to add</option>
                  {options.map((b) => (
                    <option key={b.code} value={b.code}>{b.name || b.code}</option>
                  ))}
                </select>
              </label>
              <Button type="submit" variant="outline" disabled={!choice || busy}>
                {add.isPending && <Loader2 className="animate-spin" />}
                Add branch
              </Button>
            </div>
            <label className="flex items-center gap-2 text-sm">
              <input type="checkbox" checked={makeDefault} onChange={(e) => setMakeDefault(e.target.checked)} className="size-4 accent-[var(--primary)]" />
              Make it the default branch
            </label>
          </form>
        )}
        {!user.is_active && canEdit && <p className="text-xs text-muted-foreground">Activate this user to change their city or branches.</p>}
      </CardContent>
    </Card>
  )
}
