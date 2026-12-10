'use client'

import { useMemo, useState } from 'react'
import { useForm } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { z } from 'zod'
import { Loader2 } from 'lucide-react'
import { ApiError } from '@/lib/api'
import { APPROVAL_LABEL, localInput, MODE_LABEL, toRate, type ApprovalMode, type BookingRequest } from '@/lib/bookings'
import { useBidConfig, useCreateRequest, useCustomers, useVehicleTypes } from '@/hooks/use-bookings'
import { useBranches } from '@/hooks/use-locations'
import { useLanePriorities } from '@/hooks/use-priorities'
import { useAuth } from '@/lib/auth'
import { can } from '@/lib/permissions'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Field } from '@/components/ui/field'
import { Dialog, Note, problem, selectClass } from './parts'

const schema = z
  .object({
    originBranchCode: z.string().min(1, 'Choose the origin branch'),
    destinationBranchCode: z.string().min(1, 'Choose the destination branch'),
    vehicleTypeCode: z.string().min(1, 'Choose a vehicle type'),
    baseRate: z.string().refine((v) => toRate(v) != null, 'Enter a base rate above zero, with at most two decimals'),
    customerCode: z.string().min(1, 'Choose the customer'),
    appointmentTime: z.string().min(1, 'Set the appointment time'),
    deliveryTime: z.string().min(1, 'Set the delivery time'),
    approvalMode: z.enum(['MANUAL', 'AUTO_FIRST_ACCEPT', 'AUTO_LOWEST_RATE']),
    expiryInMin: z.string().refine((v) => Number(v) >= 1 && Number(v) <= 10080, 'Between 1 and 10080 minutes'),
    bidExpiryInMin: z.string().refine((v) => Number(v) >= 1 && Number(v) <= 10080, 'Between 1 and 10080 minutes'),
  })
  .refine((v) => v.originBranchCode !== v.destinationBranchCode, { path: ['destinationBranchCode'], message: 'Must differ from the origin branch' })
  .refine((v) => !v.appointmentTime || new Date(v.appointmentTime).getTime() > Date.now(), { path: ['appointmentTime'], message: 'Must be in the future' })
  .refine((v) => new Date(v.deliveryTime) > new Date(v.appointmentTime), { path: ['deliveryTime'], message: 'Must be after the appointment time' })
type Values = z.infer<typeof schema>

const FIELDS = ['originBranchCode', 'destinationBranchCode', 'vehicleTypeCode', 'baseRate', 'customerCode', 'appointmentTime', 'deliveryTime', 'approvalMode', 'expiryInMin', 'bidExpiryInMin'] as const

/** The form filled from an earlier request. Times keep their length and time of day; a pickup already past moves
 * to the next day at the same time, so the copy can be sent as it stands. */
function copied(r: BookingRequest, now: number, bidExpiryMin: number): Values {
  const day = 24 * 3600e3
  let pickup = r.appointmentTime ? new Date(r.appointmentTime).getTime() : now + day
  const span = r.deliveryTime && r.appointmentTime ? Math.max(3600e3, new Date(r.deliveryTime).getTime() - new Date(r.appointmentTime).getTime()) : 10 * 3600e3
  while (pickup <= now + 3600e3) pickup += day
  return {
    originBranchCode: r.originBranchCode ?? '', destinationBranchCode: r.destinationBranchCode ?? '', vehicleTypeCode: r.vehicleTypeCode ?? '',
    baseRate: r.baseRate ? r.baseRate.replace(/\.00$/, '') : '', customerCode: r.customerCode ?? '',
    appointmentTime: localInput(pickup), deliveryTime: localInput(pickup + span),
    approvalMode: r.approvalMode ?? 'MANUAL', expiryInMin: String(r.expiryInMin ?? 60), bidExpiryInMin: String(bidExpiryMin),
  }
}

export function NewRequestDialog({ onClose, onCreated, copyFrom }: { onClose: () => void; onCreated: (code: string, vendors: number) => void; copyFrom?: BookingRequest }) {
  const cfg = useBidConfig().data
  const branches = useBranches()
  const customers = useCustomers()
  const types = useVehicleTypes()
  const create = useCreateRequest()
  const [failure, setFailure] = useState<string | null>(null)
  const start = useMemo(() => Date.now(), [])
  const form = useForm<Values>({
    resolver: zodResolver(schema),
    defaultValues: copyFrom ? copied(copyFrom, start, cfg?.bidExpiryMin ?? 15) : {
      originBranchCode: '', destinationBranchCode: '', vehicleTypeCode: '', baseRate: '', customerCode: '',
      appointmentTime: localInput(start + 24 * 3600e3), deliveryTime: localInput(start + 34 * 3600e3),
      approvalMode: 'MANUAL', expiryInMin: String(cfg?.requestExpiryMin ?? 60), bidExpiryInMin: String(cfg?.bidExpiryMin ?? 15),
    },
  })
  const { errors, isSubmitting } = form.formState
  // Warn when the request closes before every priority group on the lane can be asked.
  const { user, branches: assignedBranches } = useAuth()
  const lane = useLanePriorities(form.watch('originBranchCode'), form.watch('destinationBranchCode'), form.watch('vehicleTypeCode'), can(user?.role, 'bid_priorities:read'))
  const groups = new Set((lane.data ?? []).filter((p) => p.isActive !== false).map((p) => p.priority)).size
  const requestMin = Number(form.watch('expiryInMin')) || 0
  const bidMin = Number(form.watch('bidExpiryInMin')) || 0
  const reachable = bidMin > 0 ? Math.ceil(requestMin / bidMin) : groups
  const activeBranches = (branches.data ?? []).filter((b) => b.isActive === true)
  const isDispatcher = user?.role === 'dispatcher'
  const originBranches = isDispatcher
    ? activeBranches.filter((b) => assignedBranches.some((assigned) => assigned.code === b.code))
    : activeBranches
  const activeTypes = (types.data ?? []).filter((t) => t.isActive !== false)

  async function submit(v: Values) {
    setFailure(null)
    try {
      const r = await create.mutateAsync({
        originBranchCode: v.originBranchCode, destinationBranchCode: v.destinationBranchCode, customerCode: v.customerCode,
        vehicleTypeCode: v.vehicleTypeCode, baseRate: toRate(v.baseRate)!, approvalMode: v.approvalMode as ApprovalMode, expiryInMin: Number(v.expiryInMin), bidExpiryInMin: Number(v.bidExpiryInMin),
        appointmentTime: new Date(v.appointmentTime).toISOString(), deliveryTime: new Date(v.deliveryTime).toISOString(),
      })
      onCreated(r.code, r.bids?.length ?? 0)
    } catch (e) {
      // Field errors come back keyed by field name; show them in place.
      const details = e instanceof ApiError ? e.details : undefined
      let placed = false
      for (const f of FIELDS) {
        if (details && typeof details[f] === 'string') {
          form.setError(f, { message: String(details[f]).replace(/^./, (c) => c.toUpperCase()) })
          placed = true
        }
      }
      if (!placed) setFailure(problem(e))
    }
  }

  const opts = (list: { code: string; name?: string | null }[], placeholder: string) => (
    <><option value="">{placeholder}</option>{list.map((x) => <option key={x.code} value={x.code}>{x.name ?? x.code}</option>)}</>
  )

  return (
    <Dialog title={copyFrom ? `New booking request (copy of ${copyFrom.code})` : 'New booking request'} onClose={onClose}>
      <form onSubmit={form.handleSubmit(submit)} noValidate className="grid gap-4">
        {failure && <Note tone="error">{failure}</Note>}
        <div className="grid gap-4 sm:grid-cols-2">
          <Field id="nr-origin" label="Origin branch" hint={isDispatcher ? 'Choose one of your active assigned branches.' : undefined} error={errors.originBranchCode?.message}>
            <select className={selectClass} {...form.register('originBranchCode')}>{opts(originBranches, 'Choose a branch')}</select>
          </Field>
          <Field id="nr-dest" label="Destination branch" error={errors.destinationBranchCode?.message}>
            <select className={selectClass} {...form.register('destinationBranchCode')}>{opts(activeBranches, 'Choose a branch')}</select>
          </Field>
          <Field id="nr-type" label="Vehicle type" hint="Offers go to the first priority carriers for this lane and type." error={errors.vehicleTypeCode?.message}>
            <select className={selectClass} {...form.register('vehicleTypeCode')}>{opts(activeTypes, 'Choose a vehicle type')}</select>
          </Field>
          <Field id="nr-rate" label="Base rate (INR)" error={errors.baseRate?.message}>
            <Input inputMode="decimal" placeholder="e.g. 42000" {...form.register('baseRate')} />
          </Field>
          <Field id="nr-customer" label="Customer" error={errors.customerCode?.message}>
            <select className={selectClass} {...form.register('customerCode')}>{opts(customers.data ?? [], 'Choose a customer')}</select>
          </Field>
          <div className="hidden sm:block" />
          <Field id="nr-appt" label="Appointment time" error={errors.appointmentTime?.message}>
            <Input type="datetime-local" {...form.register('appointmentTime')} />
          </Field>
          <Field id="nr-delivery" label="Delivery time" error={errors.deliveryTime?.message}>
            <Input type="datetime-local" {...form.register('deliveryTime')} />
          </Field>
        </div>
        {cfg && (
          <Note>
            Response mode comes from configuration: {MODE_LABEL[cfg.bidMode]}
            {cfg.bidMode === 'ACCEPT_WITH_RATE' && <>, up to {cfg.maxBidResponses} rate updates per offer</>}. It is not set per request.
          </Note>
        )}
        <div className="grid gap-4 sm:grid-cols-2">
          <Field id="nr-approval" label="Approval" error={errors.approvalMode?.message}>
            <select className={selectClass} {...form.register('approvalMode')}>
              {(cfg?.approvalModes ?? ['MANUAL']).map((m) => <option key={m} value={m}>{APPROVAL_LABEL[m]}</option>)}
            </select>
          </Field>
          <div className="hidden sm:block" />
          <Field id="nr-expiry" label="Request open for (minutes)" error={errors.expiryInMin?.message}>
            <Input type="number" min="1" inputMode="numeric" {...form.register('expiryInMin')} />
          </Field>
          <Field id="nr-bid-expiry" label="Each offer open for (minutes)" hint="Then the next priority is asked." error={errors.bidExpiryInMin?.message}>
            <Input type="number" min="1" inputMode="numeric" {...form.register('bidExpiryInMin')} />
          </Field>
        </div>
        {groups > 1 && requestMin > 0 && bidMin > 0 && groups > reachable && (
          <Note tone="error">
            This lane has {groups} priority groups. With {bidMin}-minute offers, only the first {reachable} can be asked before the request closes after {requestMin} minutes.
            Keep the request open for at least {groups * bidMin} minutes, or shorten each offer.
          </Note>
        )}
        <div className="flex gap-2 pt-1">
          <Button type="submit" disabled={isSubmitting}>{isSubmitting && <Loader2 className="animate-spin" />}Create and send offers</Button>
          <Button type="button" variant="outline" onClick={onClose}>Cancel</Button>
        </div>
      </form>
    </Dialog>
  )
}
