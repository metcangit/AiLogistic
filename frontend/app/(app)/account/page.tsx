'use client'

import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { Loader2 } from 'lucide-react'
import { get } from '@/lib/api'
import { useAuth } from '@/lib/auth'
import { can, ROLE_LABEL } from '@/lib/permissions'
import type { City, Me } from '@/lib/types'
import { PageHeader } from '@/components/app-shell'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { Alert } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { DetailList } from '@/components/detail'
import { LoadingRows, QueryError, saveErrorMessage } from '@/components/query-state'

export default function AccountPage() {
  const { logout, logoutAll, activeBranch, switchBranch } = useAuth()
  const me = useQuery({ queryKey: ['me'], queryFn: () => get<Me>('/auth/me') })
  const cityCode = me.data?.user.cityCode
  const city = useQuery({
    queryKey: ['cities', cityCode],
    queryFn: () => get<City>(`/cities/${cityCode}`),
    enabled: !!cityCode,
  })
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)

  async function signOutEverywhere() {
    setBusy(true)
    setError(null)
    try {
      await logoutAll()
    } catch (e) {
      setError(saveErrorMessage(e))
      setBusy(false)
    }
  }

  return (
    <>
      <PageHeader title="Your account" />
      <div className="grid max-w-2xl gap-6">
        <Card>
          <CardContent>
            {me.isPending ? (
              <LoadingRows rows={3} />
            ) : me.isError ? (
              <QueryError error={me.error} what="view this profile" />
            ) : (
              <DetailList
                items={[
                  ['Full name', me.data.user.fullName],
                  ['Username', me.data.user.username],
                  ['Email', me.data.user.email],
                  ['Role', ROLE_LABEL[me.data.user.role] ?? me.data.user.role],
                  // Show the code only if the name can't be loaded, not while it is loading.
                  ['City', cityCode ? (city.data?.name ?? (city.isError ? cityCode : '…')) : 'Not assigned'],
                  ['User code', <span key="c" className="font-mono text-xs">{me.data.user.code}</span>],
                  ['Can edit locations', can(me.data.user.role, 'locations:update') ? 'Yes' : 'No'],
                ]}
              />
            )}
          </CardContent>
        </Card>

        {me.data && (
          <Card>
            <CardContent className="grid gap-3">
              <div className="grid gap-1">
                <h2 className="text-sm font-semibold">Your branches</h2>
                <p className="text-sm text-muted-foreground">
                  {me.data.branches.length === 0
                    ? 'You aren’t assigned to any branch. An administrator or manager can assign you one.'
                    : 'Requests you make use your working branch. Your default is used when you sign in on a new device.'}
                </p>
              </div>
              {me.data.branches.length > 0 && (
                <ul className="divide-y">
                  {me.data.branches.map((b) => (
                    <li key={b.code} className="flex flex-wrap items-center justify-between gap-2 py-2.5">
                      <span className="grid">
                        <span className="text-sm font-medium">{b.name || b.code}</span>
                        <span className="text-xs text-muted-foreground">{b.timezone}</span>
                      </span>
                      <span className="flex items-center gap-2">
                        {b.isDefault && <Badge>Default</Badge>}
                        {activeBranch?.code === b.code ? (
                          <Badge variant="active">Working now</Badge>
                        ) : (
                          <Button size="sm" variant="outline" onClick={() => switchBranch(b.code)}>
                            Work in this branch
                          </Button>
                        )}
                      </span>
                    </li>
                  ))}
                </ul>
              )}
            </CardContent>
          </Card>
        )}

        <Card>
          <CardContent className="grid gap-4">
            <div className="grid gap-1">
              <h2 className="text-sm font-semibold">Sessions</h2>
              <p className="text-sm text-muted-foreground">
                Signing out everywhere ends your session on every device and browser, including this one.
              </p>
            </div>
            {error && <Alert>{error}</Alert>}
            <div className="flex flex-wrap gap-2">
              <Button variant="outline" onClick={() => logout()}>
                Sign out
              </Button>
              <Button variant="destructive" onClick={signOutEverywhere} disabled={busy}>
                {busy && <Loader2 className="animate-spin" />}
                Sign out everywhere
              </Button>
            </div>
          </CardContent>
        </Card>
      </div>
    </>
  )
}
