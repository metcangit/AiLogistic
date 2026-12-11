'use client'

import { useState, type FormEvent } from 'react'
import { Pencil } from 'lucide-react'
import { NoAccess, PageHeader } from '@/components/app-shell'
import { Dialog, Note } from '@/components/bookings/parts'
import { EmptyRow, Table, Paged } from '@/components/list-toolbar'
import { LoadingRows, QueryError } from '@/components/query-state'
import { StatusBadge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Field } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { useExpiryReasons, useSaveExpiryReason, type ExpiryReason } from '@/hooks/use-booking-types'
import { useAuth } from '@/lib/auth'
import { can } from '@/lib/permissions'

/** When the booking flow records each reason, in the words a dispatcher uses. */
const WHEN: Record<string, string> = {
  NO_VENDOR_ACCEPTED: 'Every carrier asked declined or let the offer run out.',
  DEADLINE_PASSED: 'An offer or the request reached its closing time.',
  REQUEST_CANCELLED: 'A dispatcher cancels the request.',
  NO_CAPACITY: 'The carriers left had no free vehicle that day.',
  VEHICLE_DETAILS_NOT_SUBMITTED: 'A request is cancelled after the vehicle details were due.',
}

export default function ExpiryReasonsPage() {
  const { user } = useAuth()
  const canRead = can(user?.role, 'booking_types:read')
  const canManage = can(user?.role, 'booking_types:manage')
  const list = useExpiryReasons(canRead)
  const save = useSaveExpiryReason()
  const [draft, setDraft] = useState<ExpiryReason | null>(null)
  const [notice, setNotice] = useState('')
  const columns = ['Reason', 'Recorded when', 'Status', ...(canManage ? ['Actions'] : [])]

  if (!canRead) return <><PageHeader title="Expiry reasons" /><NoAccess what="view expiry reasons" /></>

  function submit(e: FormEvent) {
    e.preventDefault()
    if (!draft || save.isPending || !draft.name.trim()) return
    save.mutate({ ...draft, name: draft.name.trim(), description: draft.description?.trim() ?? '' }, {
      onSuccess: () => { setDraft(null); setNotice('Expiry reason saved.') },
    })
  }

  return <>
    <PageHeader title="Expiry reasons" description="Why a request or offer closed without a booking. The reason shows on the request, the offer and in the history. A reason switched off is not recorded." />
    {notice && <Note tone="good">{notice}</Note>}
    {draft && (
      <Dialog title="Edit expiry reason" onClose={() => { if (!save.isPending) setDraft(null) }}>
        <form onSubmit={submit} className="grid gap-3">
          <Field id="er-name" label="Name">
            <Input id="er-name" value={draft.name} maxLength={100} required autoFocus onChange={(e) => setDraft({ ...draft, name: e.target.value })} />
          </Field>
          <Field id="er-description" label="Description (optional)">
            <Input id="er-description" value={draft.description ?? ''} maxLength={500} onChange={(e) => setDraft({ ...draft, description: e.target.value })} />
          </Field>
          <label className="flex items-center gap-2 text-sm">
            <input type="checkbox" checked={draft.isActive} onChange={(e) => setDraft({ ...draft, isActive: e.target.checked })} />
            Record this reason
          </label>
          {save.isError && <Note tone="error">{save.error.message}</Note>}
          <div className="flex gap-2">
            <Button disabled={save.isPending || !draft.name.trim()}>{save.isPending ? 'Saving…' : 'Save reason'}</Button>
            <Button type="button" variant="outline" disabled={save.isPending} onClick={() => setDraft(null)}>Cancel</Button>
          </div>
        </form>
      </Dialog>
    )}
    {list.isPending ? <LoadingRows /> : list.isError ? <QueryError error={list.error} what="view expiry reasons" /> : (
      <Paged rows={list.data} noun="reasons">{(pageRows) => (
      <Table head={columns}>
        {list.data.length === 0 && <EmptyRow cols={columns.length}>No expiry reasons set up.</EmptyRow>}
        {pageRows.map((x) => (
          <tr key={x.code} className="hover:bg-muted/40">
            <td className="px-4 py-3">
              <span className="font-medium">{x.name}</span>
              {x.description && <div className="text-xs text-muted-foreground">{x.description}</div>}
            </td>
            <td className="px-4 py-3 text-sm text-muted-foreground">{WHEN[x.code] ?? ''}</td>
            <td className="px-4 py-3"><StatusBadge active={x.isActive} /></td>
            {canManage && (
              <td className="px-4 py-3">
                <Button type="button" size="sm" variant="outline" aria-label={`Edit ${x.name}`} disabled={save.isPending}
                  onClick={() => { save.reset(); setNotice(''); setDraft({ ...x }) }}><Pencil /> Edit</Button>
              </td>
            )}
          </tr>
        ))}
      </Table>
      )}</Paged>
    )}
  </>
}
