'use client'

import { Paged } from '@/components/list-toolbar'
import { offerWords } from '@/lib/wording'
import { useState } from 'react'
import { Copy, Loader2, Pencil, RadioTower } from 'lucide-react'
import { useAuth } from '@/lib/auth'
import { can } from '@/lib/permissions'
import { APPROVAL_LABEL, inr, isBidding, localInput, MODE_LABEL, timeLeft, toRate, when, type ApprovalMode, type BookingRequest } from '@/lib/bookings'
import { ApiError } from '@/lib/api'
import { useAllocationCarriers, useAssignCarrier, useBidConfig, useCancelRequest, useRebroadcast, useRequest, useUpdateRequest } from '@/hooks/use-bookings'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Field } from '@/components/ui/field'
import { BidTable } from './bid-table'
import { Facts, Note, problem, SectionLabel, selectClass, SidePanel, StatusPill } from './parts'

export function RequestPanel({ code, onClose, onCopy }: { code: string; onClose: () => void; onCopy?: (code: string) => void }) {
  const { user } = useAuth()
  const { data: r, error } = useRequest(code)
  const cancel = useCancelRequest()
  const rebroadcast = useRebroadcast()
  const [confirmCancel, setConfirmCancel] = useState(false)
  const [remarks, setRemarks] = useState('')
  const [editing, setEditing] = useState(false)
  const [notice, setNotice] = useState<{ tone: 'good' | 'error'; text: string } | null>(null)

  if (!r) {
    return <SidePanel title={code} onClose={onClose}>{error ? <Note tone="error">{problem(error)}</Note> : <p className="text-sm text-muted-foreground">Loading…</p>}</SidePanel>
  }
  const rateMode = r.bidMode === 'ACCEPT_WITH_RATE'
  const direct = r.supportBidding === false && !r.bidMode
  const canAssign = r.statusCode === 'BR_PENDING_ALLOCATION' && can(user?.role, 'bookings:approve')
  const canCancel = ['BR_PENDING_ALLOCATION', 'BR_PENDING_BID', 'BR_PENDING_APPROVAL', 'BR_VEHICLE_INFO_PENDING'].includes(r.statusCode ?? '') && can(user?.role, 'bookings:cancel')
  const bidding = isBidding(r.statusCode)
  // Terms can change only while nobody has accepted: once a carrier says yes, they said yes to these terms.
  const canEdit = r.statusCode === 'BR_PENDING_BID' && can(user?.role, 'bookings:update') && !!r.expiryDatetime && new Date(r.expiryDatetime).getTime() > Date.now()
  const canCopy = !!onCopy && can(user?.role, 'bookings:create')
  // Ask carriers that became eligible after the request went out (new vehicle, branch or priority) at the current priority.
  const canRebroadcast = bidding && can(user?.role, 'bookings:rebroadcast') && !!r.expiryDatetime && new Date(r.expiryDatetime).getTime() > Date.now()
  const done = (text: string) => setNotice({ tone: 'good', text })
  const failed = (e: unknown) => setNotice({ tone: 'error', text: problem(e) })

  return (
    <SidePanel title={r.code} onClose={onClose}
      meta={<><StatusPill code={r.statusCode} /><span className="text-muted-foreground">{r.approvalMode && APPROVAL_LABEL[r.approvalMode]}</span></>}>
      {notice && <Note tone={notice.tone}>{notice.text}</Note>}
      {editing ? (
        <EditTerms r={r} onCancel={() => setEditing(false)}
          onSaved={() => { setEditing(false); done('Request updated. Carriers already asked see the new terms.') }} />
      ) : (
      <>
      {(canEdit || canCopy || canRebroadcast) && (
        <div className="mb-3 flex flex-wrap gap-2">
          {canEdit && <Button size="sm" variant="outline" onClick={() => { setNotice(null); setEditing(true) }}><Pencil /> Edit request</Button>}
          {canCopy && <Button size="sm" variant="outline" onClick={() => onCopy!(r.code)}><Copy /> Copy as new request</Button>}
          {canRebroadcast && <Button size="sm" variant="outline" disabled={rebroadcast.isPending}
            title="Send offers to carriers that became eligible since the request went out, at the current priority."
            onClick={() => { setNotice(null); rebroadcast.mutate(r.code, {
              onSuccess: (x) => done(x.addedBidCount === 0
                ? `No new carriers to ask at priority ${r.currentPriority ?? 1}. Everyone eligible already has the offer.`
                : `Offers sent to ${x.addedBidCount} new carrier${x.addedBidCount === 1 ? '' : 's'} at priority ${r.currentPriority ?? 1}.`),
              onError: failed,
            }) }}>
            {rebroadcast.isPending ? <Loader2 className="animate-spin" /> : <RadioTower />} Rebroadcast
          </Button>}
        </div>
      )}
      <Facts items={[
        ...(r.bookingTypeName ? [['Booking type', r.bookingTypeName] as [string, string]] : []),
        ['Route', `${r.originBranchName} → ${r.destinationBranchName}`],
        ['Vehicle type', r.vehicleTypeName],
        ['Appointment', when(r.appointmentTime)],
        ['Delivery', when(r.deliveryTime)],
        ['Base rate', <span key="b" className="font-mono">{inr(r.baseRate)}</span>],
        ['Response mode', direct ? 'Direct allocation' : r.bidMode ? MODE_LABEL[r.bidMode] : '-'],
        ...(rateMode ? [['Rate submissions per vendor', r.maxBidResponses ?? 1] as [string, number]] : []),
        ['Customer', r.customerName],
        ...(!direct && r.allocationRuleName ? [['Allocation rule', r.allocationRuleName] as [string, string]] : []),
        ...(r.expiryReasonName ? [['Closed because', r.expiryReasonName] as [string, string]] : []),
        ...(!direct ? [[bidding ? 'Offers close' : 'Offers closed', `${when(r.expiryDatetime)}${bidding ? ` · ${timeLeft(r.expiryDatetime)}` : ''}`] as [string, string]] : []),
        ...(bidding && r.currentPriority != null ? [['Asking priority', String(r.currentPriority)] as [string, string]] : []),
        ...(r.vehicleInfoDueAt && r.statusCode === 'BR_VEHICLE_INFO_PENDING' ? [['Vehicle info due', when(r.vehicleInfoDueAt)] as [string, string]] : []),
      ]} />
      {r.specialInstructions && (
        <div className="mt-3 rounded-md border bg-muted/40 p-3 text-sm">
          <div className="text-xs text-muted-foreground">Special instructions</div>
          <p className="mt-0.5 whitespace-pre-line">{r.specialInstructions}</p>
        </div>
      )}
      </>
      )}

      {canAssign && <AssignCarrier code={r.code} onAssigned={() => done('Carrier assigned.')} />}
      {direct ? r.bids?.[0] && (
        <>
          <SectionLabel>Assigned carrier</SectionLabel>
          <p className="text-sm font-medium">{r.bids[0].vendorName ?? r.bids[0].vendorCode}</p>
        </>
      ) : (
        <>
          <SectionLabel>Offers</SectionLabel>
          <BidTable r={r} onNotice={setNotice} />
        </>
      )}

      {canCancel && (
        <div className="mt-4 flex flex-wrap items-center gap-2">
          {!confirmCancel ? (
            <Button variant="outline" className="border-destructive/50 text-destructive hover:bg-destructive/8" onClick={() => setConfirmCancel(true)}>Cancel request</Button>
          ) : (
            <>
              <Input className="min-w-40 flex-1" placeholder="Reason (optional)" aria-label="Reason for cancelling" value={remarks} onChange={(e) => setRemarks(e.target.value)} />
              <Button variant="destructive" disabled={cancel.isPending}
                onClick={() => cancel.mutate({ code: r.code, remarks }, { onSuccess: () => { setConfirmCancel(false); done(`${r.code} cancelled.`) }, onError: failed })}>
                {cancel.isPending && <Loader2 className="animate-spin" />}Confirm cancel
              </Button>
              <Button variant="outline" onClick={() => setConfirmCancel(false)}>Keep request</Button>
            </>
          )}
        </div>
      )}

      <SectionLabel>History</SectionLabel>
      <Paged rows={r.history ?? []} size={10} hideSingle noun="steps">{(pageHistory) => (
      <ol className="grid gap-3">
        {pageHistory.map((h, i) => (
          <li key={i} className="relative pl-5">
            <span className="absolute left-0 top-1.5 size-2.5 rounded-full bg-primary" aria-hidden />
            <div className="text-sm">
              {offerWords(h.text)}
              {!!h.vendorNames?.length && <> — <span className="font-medium">{h.vendorNames.join(', ')}</span></>}
            </div>
            {h.remarks && <div className="text-xs text-muted-foreground">“{h.remarks}”</div>}
            <div className="text-[11px] text-muted-foreground">{when(h.at)} · {h.actor}</div>
          </li>
        ))}
      </ol>
      )}</Paged>
    </SidePanel>
  )
}

function AssignCarrier({ code, onAssigned }: { code: string; onAssigned: () => void }) {
  const carriers = useAllocationCarriers(code, true)
  const assign = useAssignCarrier()
  const [carrierCode, setCarrierCode] = useState('')

  return <>
    <SectionLabel>Allocate booking</SectionLabel>
    {carriers.isPending ? <p className="text-sm text-muted-foreground">Finding eligible carriers…</p>
      : carriers.isError ? <Note tone="error">{problem(carriers.error)}</Note>
      : carriers.data.length === 0 ? <Note>No eligible carriers for this lane, vehicle type, and pickup date.</Note>
      : <form className="grid gap-3" onSubmit={(event) => {
        event.preventDefault()
        if (carrierCode && !assign.isPending) assign.mutate({ code, carrierCode }, { onSuccess: onAssigned })
      }}>
        <Field id="allocation-carrier" label="Carrier">
          <select className={selectClass} value={carrierCode} disabled={assign.isPending}
            onChange={(event) => { setCarrierCode(event.target.value); assign.reset() }}>
            <option value="">Choose an eligible carrier</option>
            {carriers.data.map((carrier) => <option key={carrier.code} value={carrier.code}>{carrier.name ?? carrier.code}</option>)}
          </select>
        </Field>
        {assign.isError && <Note tone="error">{problem(assign.error)}</Note>}
        <Button className="w-fit" disabled={!carrierCode || assign.isPending}>{assign.isPending ? 'Assigning…' : 'Assign carrier'}</Button>
      </form>}
  </>
}

/** Pickup, delivery, base rate and approval of a request nobody has accepted yet. Lane, vehicle type and customer
 * decide who was asked, so they stay: for those, copy the request as a new one and cancel this one. */
function EditTerms({ r, onCancel, onSaved }: { r: BookingRequest; onCancel: () => void; onSaved: () => void }) {
  const update = useUpdateRequest()
  const cfg = useBidConfig().data
  const ms = (iso?: string | null) => (iso ? new Date(iso).getTime() : Date.now())
  const [f, setF] = useState({
    appointmentTime: localInput(ms(r.appointmentTime)), deliveryTime: localInput(ms(r.deliveryTime)),
    baseRate: (r.baseRate ?? '').replace(/\.00$/, ''), approvalMode: (r.approvalMode ?? 'MANUAL') as ApprovalMode,
  })
  const [errors, setErrors] = useState<Record<string, string>>({})
  const [failure, setFailure] = useState<string | null>(null)
  const set = (patch: Partial<typeof f>) => setF({ ...f, ...patch })

  const save = (e: React.FormEvent) => {
    e.preventDefault()
    const rate = toRate(f.baseRate)
    const pickup = new Date(f.appointmentTime), delivery = new Date(f.deliveryTime)
    const errs: Record<string, string> = {}
    if (!rate) errs.baseRate = 'Enter a base rate above zero, with at most two decimals'
    if (Number.isNaN(pickup.getTime())) errs.appointmentTime = 'Enter a date and time'
    else if (pickup.getTime() <= Date.now() && pickup.getTime() !== ms(r.appointmentTime)) errs.appointmentTime = 'Must be in the future'
    if (Number.isNaN(delivery.getTime()) || delivery <= pickup) errs.deliveryTime = 'Must be after the appointment time'
    setErrors(errs)
    if (Object.keys(errs).length) return
    // Only what changed is sent, so an unchanged past pickup (a request created long ago) is not re-checked.
    const body: Parameters<typeof update.mutate>[0] = { code: r.code, version: r.version ?? 0 }
    if (localInput(ms(r.appointmentTime)) !== f.appointmentTime) body.appointmentTime = pickup.toISOString()
    if (localInput(ms(r.deliveryTime)) !== f.deliveryTime) body.deliveryTime = delivery.toISOString()
    if (rate !== toRate(r.baseRate ?? '')) body.baseRate = rate!
    if (f.approvalMode !== r.approvalMode) body.approvalMode = f.approvalMode
    if (Object.keys(body).length === 2) { onCancel(); return }
    setFailure(null)
    update.mutate(body, {
      onSuccess: onSaved,
      onError: (err) => {
        const details = err instanceof ApiError ? err.details : undefined
        const placed: Record<string, string> = {}
        for (const k of ['appointmentTime', 'deliveryTime', 'baseRate', 'approvalMode']) {
          if (details && typeof details[k] === 'string') placed[k] = String(details[k]).replace(/^./, (c) => c.toUpperCase())
        }
        setErrors(placed)
        if (!Object.keys(placed).length) setFailure(problem(err))
      },
    })
  }

  return (
    <form onSubmit={save} noValidate className="mb-4 grid gap-4 rounded-lg border p-4">
      <h3 className="text-sm font-semibold">Edit request</h3>
      <p className="text-xs text-muted-foreground">
        {r.originBranchName} → {r.destinationBranchName}, {r.vehicleTypeName}, {r.customerName}. To change the route, vehicle type or customer, copy it as a new request and cancel this one.
      </p>
      {failure && <Note tone="error">{failure}</Note>}
      <div className="grid gap-4 sm:grid-cols-2">
        <Field id="er-appt" label="Appointment time" error={errors.appointmentTime}>
          <Input type="datetime-local" value={f.appointmentTime} onChange={(e) => set({ appointmentTime: e.target.value })} />
        </Field>
        <Field id="er-delivery" label="Delivery time" error={errors.deliveryTime}>
          <Input type="datetime-local" value={f.deliveryTime} onChange={(e) => set({ deliveryTime: e.target.value })} />
        </Field>
        <Field id="er-rate" label="Base rate (INR)" error={errors.baseRate}>
          <Input inputMode="decimal" value={f.baseRate} onChange={(e) => set({ baseRate: e.target.value })} />
        </Field>
        <Field id="er-approval" label="Approval" error={errors.approvalMode}>
          <select className={selectClass} value={f.approvalMode} onChange={(e) => set({ approvalMode: e.target.value as ApprovalMode })}>
            {(cfg?.approvalModes ?? (['MANUAL', 'AUTO_FIRST_ACCEPT', 'AUTO_LOWEST_RATE'] as ApprovalMode[]))
              .filter((m) => !r.bookingTypeCode || r.bidMode !== 'ACCEPT_ONLY' || m !== 'AUTO_LOWEST_RATE')
              .map((m) => <option key={m} value={m}>{APPROVAL_LABEL[m]}</option>)}
          </select>
        </Field>
      </div>
      <div className="flex gap-2">
        <Button type="submit" disabled={update.isPending}>{update.isPending && <Loader2 className="animate-spin" />}Save changes</Button>
        <Button type="button" variant="outline" onClick={onCancel}>Cancel</Button>
      </div>
    </form>
  )
}
