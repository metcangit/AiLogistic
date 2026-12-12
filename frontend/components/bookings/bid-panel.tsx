'use client'

import { Paged } from '@/components/list-toolbar'
import { offerCode } from '@/lib/wording'
import { useState, type ReactNode } from 'react'
import { Loader2 } from 'lucide-react'
import { inr, isBidding, MODE_LABEL, timeLeft, toRate, when } from '@/lib/bookings'
import { useAccept, useBid, useDecline, useMyFieldExecutives, useMyVehicles, useResponses, useUpdateRate, useVehicleDetails } from '@/hooks/use-bookings'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Field } from '@/components/ui/field'
import { ApiError } from '@/lib/api'
import { Facts, Note, problem, SectionLabel, selectClass, SidePanel, StatusPill } from './parts'

/** Select value for typing a vehicle or driver in by hand. */
const MANUAL = '__manual__'

export function BidPanel({ code, onClose }: { code: string; onClose: () => void }) {
  const { data: b, error } = useBid(code)
  const r = b?.request
  const resp = useResponses(code)
  const accept = useAccept()
  const decline = useDecline()
  const [declining, setDeclining] = useState(false)
  const [reason, setReason] = useState('')
  const rateUp = useUpdateRate()
  const veh = useVehicleDetails()
  const approved = b?.statusCode === 'BB_APPROVED'
  const vehicles = useMyVehicles(approved ? r?.vehicleTypeCode : null)
  const drivers = useMyFieldExecutives(approved)
  const [rate, setRate] = useState('')
  const [f, setF] = useState({ vehicleCode: '', vehicleNumber: '', driverCode: '', driverName: '', driverPhone: '', helperDriverCode: '' })
  const [notice, setNotice] = useState<{ tone: 'good' | 'error'; text: string } | null>(null)

  if (!b || !r) {
    return <SidePanel title={offerCode(code)} onClose={onClose}>{error ? <Note tone="error">{problem(error)}</Note> : <p className="text-sm text-muted-foreground">Loading…</p>}</SidePanel>
  }
  const rateMode = r.bidMode === 'ACCEPT_WITH_RATE'
  const max = r.maxBidResponses ?? 1
  const left = max - (b.responseCount ?? 0)
  const open = isBidding(r.statusCode)
  const rateValue = toRate(rate)
  // The allocation rule may cap the rate; a higher one is refused, so say so before the vendor sends it.
  const cap = r.maxRate != null ? Number(r.maxRate) : null
  const overCap = rateValue != null && cap != null && Number(rateValue) > cap
  const rateOk = rateValue != null && !overCap
  const capError = overCap ? `Above the highest rate accepted, ${inr(r.maxRate)}` : undefined
  const capHint = cap != null ? ` · highest accepted ${inr(r.maxRate)}` : ''
  const baseOverCap = !rateMode && cap != null && r.baseRate != null && Number(r.baseRate) > cap
  // A pending bid has its own, shorter deadline; after accepting, the request's deadline is the one that matters.
  const respondBy = b.statusCode === 'BB_PENDING' ? (b.expiryDatetime ?? r.expiryDatetime) : r.expiryDatetime
  const done = (text: string) => { setNotice({ tone: 'good', text }); setRate('') }
  const failed = (e: unknown) => {
    // Show which fields the server refused, e.g. "enter a phone number such as 98765 43210".
    const details = e instanceof ApiError && e.details ? Object.values(e.details).filter((v) => typeof v === 'string') : []
    setNotice({ tone: 'error', text: [problem(e), ...details.map((d) => String(d).replace(/^./, (c) => c.toUpperCase()) + '.')].join(' ') })
  }
  const manualVehicle = f.vehicleCode === MANUAL
  const manualDriver = f.driverCode === MANUAL
  const vehicleReady = manualVehicle ? f.vehicleNumber.trim().length >= 4 : !!f.vehicleCode
  const driverReady = manualDriver ? !!f.driverName.trim() && f.driverPhone.replace(/\D/g, '').length >= 7 : !!f.driverCode

  return (
    <SidePanel title={offerCode(b.code)} meta={<><StatusPill code={b.statusCode} /><span className="font-mono text-xs text-muted-foreground">{r.code}</span></>} onClose={onClose}>
      {notice && <Note tone={notice.tone}>{notice.text}</Note>}
      <Facts items={[
        ['Route', `${r.originBranchName} → ${r.destinationBranchName}`],
        ['Vehicle type', r.vehicleTypeName],
        ['Appointment', when(r.appointmentTime)],
        ['Delivery', when(r.deliveryTime)],
        ['Base rate', <span key="b" className="font-mono">{inr(r.baseRate)}</span>],
        ['Response mode', r.bidMode ? MODE_LABEL[r.bidMode] : '-'],
        ...(rateMode ? [['Rate submission limit', max] as [string, number]] : []),
        ...(open ? [['Respond by', `${when(respondBy)} · ${timeLeft(respondBy)}`] as [string, string]] : []),
        ...(b.expiryReasonName ? [['Closed because', b.expiryReasonName] as [string, string]] : []),
        ...(b.rate != null ? [['Your rate', <span key="r" className="font-mono">{inr(b.rate)}{b.rank != null && <span className="font-sans text-muted-foreground"> · rank {b.rank}</span>}</span>] as [string, ReactNode]] : []),
      ]} />
      {r.specialInstructions && (
        <div className="mt-3 rounded-md border bg-muted/40 p-3 text-sm">
          <div className="text-xs text-muted-foreground">Special instructions from the dispatcher</div>
          <p className="mt-0.5 whitespace-pre-line">{r.specialInstructions}</p>
        </div>
      )}

      <SectionLabel>Your response</SectionLabel>
      {b.statusCode === 'BB_PENDING' && open && (
        <div className="grid gap-3">
          {baseOverCap && <Note tone="error">The base rate is above the highest rate this booking accepts, so it cannot be accepted. Decline it, or ask the dispatcher.</Note>}
          <Note>{rateMode
            ? `Enter the rate you can do this trip for. You can change it up to ${max - 1} more time${max - 1 === 1 ? '' : 's'} after accepting.`
            : `Accepting confirms you can supply this vehicle at the base rate of ${inr(r.baseRate)}.`}</Note>
          {rateMode && (
            <Field id="bid-rate" label="Your rate (INR)" hint={`Base rate ${inr(r.baseRate)}${capHint}`} error={capError}>
              <Input inputMode="decimal" value={rate} onChange={(e) => setRate(e.target.value)} />
            </Field>
          )}
          <div>
            <Button disabled={accept.isPending || (rateMode && !rateOk) || baseOverCap}
              onClick={() => accept.mutate({ code: b.code, rate: rateMode ? rateValue! : undefined, version: b.version }, {
                onSuccess: (x) => done(x.autoApproved ? 'Accepted and approved automatically. Add the vehicle and driver below.' : 'Booking accepted. The dispatcher sees your response now.'),
                onError: failed,
              })}>
              {accept.isPending && <Loader2 className="animate-spin" />}{rateMode ? 'Accept' : 'Accept booking'}
            </Button>
            {!declining && <Button variant="outline" className="ml-2" onClick={() => setDeclining(true)}>Decline</Button>}
          </div>
          {declining && (
            <div className="grid gap-3 rounded-md border p-3">
              <Field id="bid-decline-reason" label="Reason (optional)" hint="The dispatcher sees it in the history. The request goes to the next carriers.">
                <Input value={reason} maxLength={500} onChange={(e) => setReason(e.target.value)} />
              </Field>
              <div className="flex flex-wrap gap-2">
                <Button variant="destructive" disabled={decline.isPending}
                  onClick={() => decline.mutate({ code: b.code, remarks: reason.trim() || undefined, version: b.version }, {
                    onSuccess: () => { setDeclining(false); setReason(''); done('Offer declined. The dispatcher sees it in the history.') },
                    onError: failed,
                  })}>
                  {decline.isPending && <Loader2 className="animate-spin" />}Decline this request
                </Button>
                <Button variant="ghost" onClick={() => { setDeclining(false); setReason('') }}>Keep it open</Button>
              </div>
            </div>
          )}
        </div>
      )}

      {b.statusCode === 'BB_ACCEPTED' && open && rateMode && (left > 0 ? (
        <div className="grid gap-3">
          <Note>Accepted at {inr(b.rate)}. You can change your rate {left} more time{left === 1 ? '' : 's'} until the dispatcher approves an offer.</Note>
          <Field id="bid-new-rate" label="New rate (INR)" hint={cap != null ? `Highest accepted ${inr(r.maxRate)}` : undefined} error={capError}>
            <Input inputMode="decimal" value={rate} onChange={(e) => setRate(e.target.value)} />
          </Field>
          <div>
            <Button disabled={rateUp.isPending || !rateOk} onClick={() => rateUp.mutate({ code: b.code, rate: rateValue! }, { onSuccess: () => done('Rate updated.'), onError: failed })}>
              {rateUp.isPending && <Loader2 className="animate-spin" />}Update rate
            </Button>
          </div>
        </div>
      ) : <Note>Accepted at {inr(b.rate)}. You’ve reached your rate submission limit. Waiting for the dispatcher.</Note>)}
      {b.statusCode === 'BB_ACCEPTED' && open && !rateMode && <Note>Accepted. Waiting for the dispatcher to approve.</Note>}
      {b.statusCode === 'BB_ACCEPTED' && !open && <Note>Offers have closed. Waiting for the dispatcher to approve one.</Note>}

      {approved && (
        <div className="grid gap-3">
          <Note tone="good">Your offer was approved. Add the vehicle and driver to confirm the booking{r.vehicleInfoDueAt ? ` by ${when(r.vehicleInfoDueAt)}` : ''}.</Note>
          <Choice name="vehicle-source" legend="Vehicle" value={manualVehicle ? 'add' : 'pick'}
            options={[['pick', 'Select from my fleet'], ['add', 'Add a new vehicle']]}
            onChange={(v) => setF({ ...f, vehicleCode: v === 'add' ? MANUAL : '' })} />
          {manualVehicle ? (
            <Field id="bid-vehicle-number" label="Registration number" hint={`It is added to your fleet as a ${r.vehicleTypeName}.`}>
              <Input value={f.vehicleNumber} maxLength={20} placeholder="e.g. HR 26 DK 1234" autoCapitalize="characters"
                onChange={(e) => setF({ ...f, vehicleNumber: e.target.value.toUpperCase() })} />
            </Field>
          ) : (
            <Field id="bid-vehicle" label="Fleet vehicle" hint={`Active ${r.vehicleTypeName} vehicles of your fleet`}>
              <select className={selectClass} value={f.vehicleCode} onChange={(e) => setF({ ...f, vehicleCode: e.target.value })}>
                <option value="">Choose a vehicle</option>
                {vehicles.data?.map((v) => <option key={v.code} value={v.code}>{v.registrationNumber}</option>)}
              </select>
            </Field>
          )}
          <Choice name="driver-source" legend="Driver" value={manualDriver ? 'add' : 'pick'}
            options={[['pick', 'Select from my drivers'], ['add', 'Enter driver details']]}
            onChange={(v) => setF({ ...f, driverCode: v === 'add' ? MANUAL : '' })} />
          <div className="grid gap-3 sm:grid-cols-2">
            {manualDriver ? (
              <>
                <Field id="bid-driver-name" label="Driver name">
                  <Input value={f.driverName} maxLength={100} autoComplete="off" onChange={(e) => setF({ ...f, driverName: e.target.value })} />
                </Field>
                <Field id="bid-driver-phone" label="Driver phone">
                  <Input type="tel" inputMode="tel" value={f.driverPhone} maxLength={20} placeholder="e.g. 98765 43210" autoComplete="off"
                    onChange={(e) => setF({ ...f, driverPhone: e.target.value })} />
                </Field>
              </>
            ) : (
              <Field id="bid-driver" label="Fleet driver">
                <select className={selectClass} value={f.driverCode} onChange={(e) => setF({ ...f, driverCode: e.target.value, helperDriverCode: e.target.value === f.helperDriverCode ? '' : f.helperDriverCode })}>
                  <option value="">Choose a driver</option>
                  {drivers.data?.map((d) => <option key={d.code} value={d.code}>{d.name}</option>)}
                </select>
              </Field>
            )}
            <Field id="bid-helper" label="Helper driver (optional)">
              <select className={selectClass} value={f.helperDriverCode} onChange={(e) => setF({ ...f, helperDriverCode: e.target.value })}>
                <option value="">None</option>
                {drivers.data?.filter((d) => d.code !== f.driverCode).map((d) => <option key={d.code} value={d.code}>{d.name}</option>)}
              </select>
            </Field>
          </div>
          {vehicles.data?.length === 0 && !manualVehicle && <Note>Your fleet has no active {r.vehicleTypeName}. Choose “Add a new vehicle” to type it in.</Note>}
          <div>
            <Button disabled={veh.isPending || !vehicleReady || !driverReady}
              onClick={() => veh.mutate({
                code: b.code, helperDriverCode: f.helperDriverCode,
                ...(manualVehicle ? { vehicleNumber: f.vehicleNumber } : { vehicleCode: f.vehicleCode }),
                ...(manualDriver ? { driverName: f.driverName, driverPhone: f.driverPhone } : { driverCode: f.driverCode }),
              }, { onSuccess: () => done('Booking confirmed.'), onError: failed })}>
              {veh.isPending && <Loader2 className="animate-spin" />}Confirm booking
            </Button>
          </div>
        </div>
      )}

      {b.statusCode === 'BB_CONFIRMED' && (
        <Note tone="good">Booking confirmed with {b.vehicleNumber ?? b.vehicleCode}, driver {b.driverName ?? b.driverCode}{b.driverPhone ? ` (${b.driverPhone})` : ''}{b.helperDriverName ? `, helper ${b.helperDriverName}` : ''}.</Note>
      )}
      {['BB_REJECTED', 'BB_EXPIRED', 'BB_CANCELLED'].includes(b.statusCode ?? '') && !notice && <Note>This offer is closed. No further action is possible.</Note>}
      {b.statusCode === 'BB_PENDING' && !open && <Note>Offers on this request have closed.</Note>}

      {rateMode && (resp.data?.length ?? 0) > 0 && (
        <>
          <SectionLabel>Your rate history</SectionLabel>
          <Paged rows={resp.data!} size={10} hideSingle noun="rates">{(pageResp) => (
          <table className="w-full text-sm">
            <thead className="text-xs text-muted-foreground"><tr className="border-b"><th className="py-1.5 text-left font-medium">#</th><th className="py-1.5 text-left font-medium">Rate</th><th className="py-1.5 text-left font-medium">Rank then</th><th className="py-1.5 text-left font-medium">When</th></tr></thead>
            <tbody>{pageResp.map((x) => <tr key={x.sequence} className="border-b"><td className="py-2">{x.sequence}</td><td className="py-2 font-mono">{inr(x.rate)}</td><td className="py-2">{x.rank ?? '-'}</td><td className="py-2 text-muted-foreground">{when(x.createdAt)}</td></tr>)}</tbody>
          </table>
          )}</Paged>
        </>
      )}
    </SidePanel>
  )
}

/** Two side-by-side choices (radio buttons styled as a switch), e.g. pick from the fleet or add a new one. */
function Choice({ name, legend, value, options, onChange }: {
  name: string; legend: string; value: string; options: [string, string][]; onChange: (v: string) => void
}) {
  return (
    <fieldset className="grid gap-1.5">
      <legend className="mb-1.5 text-sm font-medium">{legend}</legend>
      <div className="grid grid-cols-2 gap-1 rounded-lg border bg-muted/40 p-1">
        {options.map(([v, label]) => (
          <label key={v} className={`flex cursor-pointer items-center justify-center rounded-md px-2 py-1.5 text-center text-sm transition-colors has-[:focus-visible]:ring-2 has-[:focus-visible]:ring-ring ${value === v ? 'bg-card font-medium shadow-sm' : 'text-muted-foreground hover:text-foreground'}`}>
            <input type="radio" name={name} value={v} checked={value === v} onChange={() => onChange(v)} className="sr-only" />
            {label}
          </label>
        ))}
      </div>
    </fieldset>
  )
}
