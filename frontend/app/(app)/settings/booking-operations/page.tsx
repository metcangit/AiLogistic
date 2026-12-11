'use client'

import { useState, type FormEvent } from 'react'
import { NoAccess, PageHeader } from '@/components/app-shell'
import { Note, problem, StatusPill } from '@/components/bookings/parts'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Field } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { useRebroadcast, useRequest, useRunExpiry } from '@/hooks/use-bookings'
import { useAuth } from '@/lib/auth'
import { isBidding } from '@/lib/bookings'
import { can } from '@/lib/permissions'

export default function BookingOperationsPage() {
  const { user } = useAuth()
  const canRunExpiry = can(user?.role, 'bookings:run_jobs')
  const canRebroadcast = can(user?.role, 'bookings:rebroadcast')

  return <>
    <PageHeader title="Booking operations" />
    {!canRunExpiry && !canRebroadcast ? <NoAccess what="run booking operations" /> : (
      <div className="grid max-w-5xl items-start gap-4 md:grid-cols-2">
        {canRunExpiry && <ExpiryJob />}
        {canRebroadcast && <RebroadcastRequest />}
      </div>
    )}
  </>
}

function ExpiryJob() {
  const expiry = useRunExpiry()
  const processed = expiry.data?.processed.length

  return (
    <Card>
      <CardHeader>
        <CardTitle>Expiry job</CardTitle>
        <CardDescription>Process due offers and booking deadlines. Requests can move to the next priority or close.</CardDescription>
      </CardHeader>
      <CardContent>
        {expiry.isError && <Note tone="error">{problem(expiry.error)}</Note>}
        {processed !== undefined && <Note tone="good">{processed === 0
          ? 'Nothing was due.'
          : `Updated ${processed} booking request${processed === 1 ? '' : 's'}.`}</Note>}
        <Button variant="outline" disabled={expiry.isPending} onClick={() => expiry.mutate()}>
          {expiry.isPending ? 'Running expiry job…' : 'Run expiry job now'}
        </Button>
      </CardContent>
    </Card>
  )
}

function RebroadcastRequest() {
  const rebroadcast = useRebroadcast()
  const [input, setInput] = useState('')
  const [lookupCode, setLookupCode] = useState('')
  const code = input.trim().toUpperCase()
  const validCode = /^BKR-[0-9]{6,}$/.test(code)
  const request = useRequest(lookupCode === code ? lookupCode : null)
  const booking = request.error ? undefined : request.data
  const open = booking && isBidding(booking.statusCode)
  const sent = rebroadcast.data?.addedBidCount

  function findBooking(e: FormEvent) {
    e.preventDefault()
    if (!validCode || rebroadcast.isPending) return
    if (lookupCode === code) void request.refetch()
    else setLookupCode(code)
  }

  return (
    <Card>
      <CardHeader>
        <CardTitle>Rebroadcast</CardTitle>
        <CardDescription>Send offers to newly eligible carriers at the current priority for an open booking.</CardDescription>
      </CardHeader>
      <CardContent className="grid gap-3">
        <form onSubmit={findBooking} className="flex flex-wrap items-end gap-2">
          <div className="min-w-40 flex-1">
            <Field id="rebroadcast-booking-code" label="Booking code">
              <Input value={input} placeholder="BKR-000001" autoComplete="off" disabled={rebroadcast.isPending}
                onChange={(e) => { setInput(e.target.value); rebroadcast.reset() }} />
            </Field>
          </div>
          <Button type="submit" variant="outline" disabled={!validCode || request.isFetching || rebroadcast.isPending}>Find booking</Button>
        </form>
        {request.isLoading && <p className="text-sm text-muted-foreground">Finding booking…</p>}
        {request.isError && <Note tone="error">{problem(request.error)}</Note>}
        {booking && <>
          <div className="flex flex-wrap items-center gap-2 text-sm">
            <span className="font-medium">{booking.code}</span>
            <span>{booking.originBranchName} → {booking.destinationBranchName}</span>
            <StatusPill code={booking.statusCode} />
          </div>
          {!open && <Note>Rebroadcast is available while offers are open.</Note>}
          {rebroadcast.isError && <Note tone="error">{problem(rebroadcast.error)}</Note>}
          {sent !== undefined && <Note tone="good">{sent === 0
            ? 'No new eligible carriers at this priority.'
            : `Sent ${sent} new offer${sent === 1 ? '' : 's'}.`}</Note>}
          <div>
            <Button variant="outline" disabled={!open || rebroadcast.isPending} onClick={() => rebroadcast.mutate(booking.code)}>
              {rebroadcast.isPending ? 'Rebroadcasting…' : 'Rebroadcast booking'}
            </Button>
          </div>
        </>}
      </CardContent>
    </Card>
  )
}
