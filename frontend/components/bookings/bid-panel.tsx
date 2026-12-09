'use client'

import { useState, type ReactNode } from 'react'
import { Loader2 } from 'lucide-react'
import { inr, isBidding, MODE_LABEL, timeLeft, when } from '@/lib/bookings'
import { useAccept, useBid, useMyFieldExecutives, useMyVehicles, useResponses, useUpdateRate, useVehicleDetails } from '@/hooks/use-bookings'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Field } from '@/components/ui/field'
import { Facts, Note, problem, SectionLabel, selectClass, SidePanel, StatusPill } from './parts'

export function BidPanel({ code, onClose }: { code: string; onClose: () => void }) {
  const { data: b, error } = useBid(code)
  const r = b?.request
  const resp = useResponses(code)
  const accept = useAccept()
  const rateUp = useUpdateRate()
  const veh = useVehicleDetails()
  const approved = b?.statusCode === 'BB_APPROVED'
  const vehicles = useMyVehicles(approved ? r?.vehicleType : null)
  const drivers = useMyFieldExecutives(approved)
  const [rate, setRate] = useState('')
  const [f, setF] = useState({ vehicle: '', driver: '', helperDriver: '' })
  const [notice, setNotice] = useState<{ tone: 'good' | 'error'; text: string } | null>(null)

  if (!b || !r) {
    return <SidePanel title={code} onClose={onClose}>{error ? <Note tone="error">{problem(error)}</Note> : <p className="text-sm text-muted-foreground">Loading…</p>}</SidePanel>
  }
  const rateMode = r.bidMode === 'ACCEPT_WITH_RATE'
  const max = r.maxBidResponses ?? 1
  const left = max - (b.responseCount ?? 0)
  const open = isBidding(r.statusCode)
  const rateOk = Number(rate) > 0
  // A pending bid has its own, shorter deadline; after accepting, the request's deadline is the one that matters.
  const respondBy = b.statusCode === 'BB_PENDING' ? (b.expiryDatetime ?? r.expiryDatetime) : r.expiryDatetime
  const done = (text: string) => { setNotice({ tone: 'good', text }); setRate('') }
  const failed = (e: unknown) => setNotice({ tone: 'error', text: problem(e) })

  return (
    <SidePanel title={b.code} meta={<><StatusPill code={b.statusCode} /><span className="font-mono text-xs text-muted-foreground">{r.code}</span></>} onClose={onClose}>
      {notice && <Note tone={notice.tone}>{notice.text}</Note>}
      <Facts items={[
        ['Route', `${r.originBranchName} → ${r.destinationBranchName}`],
        ['Vehicle type', r.vehicleTypeName],
        ['Appointment', when(r.appointmentTime)],
        ['Delivery', when(r.deliveryTime)],
        ['Base rate', <span key="b" className="font-mono">{inr(r.baseRate)}</span>],
        ['Bid mode', r.bidMode ? `${MODE_LABEL[r.bidMode]}${rateMode ? ` · up to ${max} rate updates` : ''}` : '-'],
        ...(open ? [['Respond by', `${when(respondBy)} · ${timeLeft(respondBy)}`] as [string, string]] : []),
        ...(b.rate != null ? [['Your rate', <span key="r" className="font-mono">{inr(b.rate)}{b.rank != null && <span className="font-sans text-muted-foreground"> · rank {b.rank}</span>}</span>] as [string, ReactNode]] : []),
      ]} />

      <SectionLabel>Your response</SectionLabel>
      {b.statusCode === 'BB_PENDING' && open && (
        <div className="grid gap-3">
          <Note>{rateMode
            ? `Enter the rate you can do this trip for. You can change it up to ${max - 1} more time${max - 1 === 1 ? '' : 's'} after accepting.`
            : `Accepting confirms you can supply this vehicle at the base rate of ${inr(r.baseRate)}.`}</Note>
          {rateMode && (
            <Field id="bid-rate" label="Your rate (INR)" hint={`Base rate ${inr(r.baseRate)}`}>
              <Input type="number" min="1" inputMode="numeric" value={rate} onChange={(e) => setRate(e.target.value)} />
            </Field>
          )}
          <div>
            <Button disabled={accept.isPending || (rateMode && !rateOk)}
              onClick={() => accept.mutate({ code: b.code, rate: rateMode ? Number(rate) : undefined, version: b.version }, {
                onSuccess: (x) => done(x.autoApproved ? 'Accepted and approved automatically. Add the vehicle and driver below.' : 'Booking accepted. The dispatcher sees your response now.'),
                onError: failed,
              })}>
              {accept.isPending && <Loader2 className="animate-spin" />}{rateMode ? 'Accept with this rate' : 'Accept booking'}
            </Button>
          </div>
        </div>
      )}

      {b.statusCode === 'BB_ACCEPTED' && open && rateMode && (left > 0 ? (
        <div className="grid gap-3">
          <Note>Accepted at {inr(b.rate)}. You can change your rate {left} more time{left === 1 ? '' : 's'} until the dispatcher approves a bid.</Note>
          <Field id="bid-new-rate" label="New rate (INR)">
            <Input type="number" min="1" inputMode="numeric" value={rate} onChange={(e) => setRate(e.target.value)} />
          </Field>
          <div>
            <Button disabled={rateUp.isPending || !rateOk} onClick={() => rateUp.mutate({ code: b.code, rate: Number(rate) }, { onSuccess: () => done('Rate updated.'), onError: failed })}>
              {rateUp.isPending && <Loader2 className="animate-spin" />}Update rate
            </Button>
          </div>
        </div>
      ) : <Note>Accepted at {inr(b.rate)}. You have used all {max} rate updates. Waiting for the dispatcher.</Note>)}
      {b.statusCode === 'BB_ACCEPTED' && open && !rateMode && <Note>Accepted. Waiting for the dispatcher to approve.</Note>}
      {b.statusCode === 'BB_ACCEPTED' && !open && <Note>Bidding has closed. Waiting for the dispatcher to approve a bid.</Note>}

      {approved && (
        <div className="grid gap-3">
          <Note tone="good">Your bid was approved. Add the vehicle and driver to confirm the booking{r.vehicleInfoDueAt ? ` by ${when(r.vehicleInfoDueAt)}` : ''}.</Note>
          <Field id="bid-vehicle" label="Vehicle" hint={`Active ${r.vehicleTypeName} vehicles of your fleet`}>
            <select className={selectClass} value={f.vehicle} onChange={(e) => setF({ ...f, vehicle: e.target.value })}>
              <option value="">Choose a vehicle</option>
              {vehicles.data?.map((v) => <option key={v.code} value={v.code}>{v.registrationNumber}</option>)}
            </select>
          </Field>
          <div className="grid gap-3 sm:grid-cols-2">
            <Field id="bid-driver" label="Driver">
              <select className={selectClass} value={f.driver} onChange={(e) => setF({ ...f, driver: e.target.value, helperDriver: e.target.value === f.helperDriver ? '' : f.helperDriver })}>
                <option value="">Choose a driver</option>
                {drivers.data?.map((d) => <option key={d.code} value={d.code}>{d.name}</option>)}
              </select>
            </Field>
            <Field id="bid-helper" label="Helper driver (optional)">
              <select className={selectClass} value={f.helperDriver} onChange={(e) => setF({ ...f, helperDriver: e.target.value })}>
                <option value="">None</option>
                {drivers.data?.filter((d) => d.code !== f.driver).map((d) => <option key={d.code} value={d.code}>{d.name}</option>)}
              </select>
            </Field>
          </div>
          {vehicles.data?.length === 0 && <Note tone="error">Your fleet has no active {r.vehicleTypeName}. Ask the administrator to add one.</Note>}
          <div>
            <Button disabled={veh.isPending || !f.vehicle || !f.driver}
              onClick={() => veh.mutate({ code: b.code, ...f }, { onSuccess: () => done('Booking confirmed.'), onError: failed })}>
              {veh.isPending && <Loader2 className="animate-spin" />}Confirm booking
            </Button>
          </div>
        </div>
      )}

      {b.statusCode === 'BB_CONFIRMED' && (
        <Note tone="good">Booking confirmed with {b.vehicleNumber ?? b.vehicle}, driver {b.driverName ?? b.driver}{b.helperDriverName ? `, helper ${b.helperDriverName}` : ''}.</Note>
      )}
      {['BB_REJECTED', 'BB_EXPIRED', 'BB_CANCELLED'].includes(b.statusCode ?? '') && <Note>This bid is closed. No further action is possible.</Note>}
      {b.statusCode === 'BB_PENDING' && !open && <Note>Bidding on this request has closed.</Note>}

      {rateMode && (resp.data?.length ?? 0) > 0 && (
        <>
          <SectionLabel>Your rate history</SectionLabel>
          <table className="w-full text-sm">
            <thead className="text-xs text-muted-foreground"><tr className="border-b"><th className="py-1.5 text-left font-medium">#</th><th className="py-1.5 text-left font-medium">Rate</th><th className="py-1.5 text-left font-medium">Rank then</th><th className="py-1.5 text-left font-medium">When</th></tr></thead>
            <tbody>{resp.data!.map((x) => <tr key={x.sequence} className="border-b"><td className="py-2">{x.sequence}</td><td className="py-2 font-mono">{inr(x.rate)}</td><td className="py-2">{x.rank ?? '-'}</td><td className="py-2 text-muted-foreground">{when(x.createdAt)}</td></tr>)}</tbody>
          </table>
        </>
      )}
    </SidePanel>
  )
}
