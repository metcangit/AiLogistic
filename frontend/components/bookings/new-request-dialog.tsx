'use client'

import { useMemo, useState } from 'react'
import { useForm } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { z } from 'zod'
import { Loader2 } from 'lucide-react'
import { ApiError } from '@/lib/api'
import { APPROVAL_LABEL, localInput, MODE_LABEL, toRate, type ApprovalMode, type BookingRequest } from '@/lib/bookings'
import { useBidConfig, useCreateRequest, useCustomers, useVehicleTypes } from '@/hooks/use-bookings'
import { useBookingTypes } from '@/hooks/use-booking-types'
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
    bookingTypeCode: z.string(),
    originBranchCode: z.string().min(1, 'Choose the origin branch'),
    destinationBranchCode: z.string().min(1, 'Choose the destination branch'),
    vehicleTypeCode: z.string().min(1, 'Choose a vehicle type'),
    baseRate: z.string().refine((v) => toRate(v) != null, 'Enter a base rate above zero, with at most two decimals'),
    customerCode: z.string().min(1, 'Choose the customer'),
    appointmentTime: z.string().min(1, 'Set the appointment time'),
    deliveryTime: z.string().min(1, 'Set the delivery time'),
    approvalMode: z.enum(['MANUAL', 'AUTO_FIRST_ACCEPT', 'AUTO_LOWEST_RATE']),
    expiryInMin: z.string(),
    bidExpiryInMin: z.string(),
  })
  .refine((v) => /^[1-9]\d*$/.test(v.expiryInMin) && Number(v.expiryInMin) <= 10080,
    { path: ['expiryInMin'], message: 'Enter a whole number between 1 and 10080' })
  .refine((v) => /^[1-9]\d*$/.test(v.bidExpiryInMin) && Number(v.bidExpiryInMin) <= 10080,
    { path: ['bidExpiryInMin'], message: 'Enter a whole number between 1 and 10080' })
  .refine((v) => v.originBranchCode !== v.destinationBranchCode, { path: ['destinationBranchCode'], message: 'Must differ from the origin branch' })
  .refine((v) => !v.appointmentTime || new Date(v.appointmentTime).getTime() > Date.now(), { path: ['appointmentTime'], message: 'Must be in the future' })
  .refine((v) => new Date(v.deliveryTime) > new Date(v.appointmentTime), { path: ['deliveryTime'], message: 'Must be after the appointment time' })
type Values = z.infer<typeof schema>

const FIELDS = ['bookingTypeCode', 'originBranchCode', 'destinationBranchCode', 'vehicleTypeCode', 'baseRate', 'customerCode', 'appointmentTime', 'deliveryTime', 'approvalMode', 'expiryInMin', 'bidExpiryInMin'] as const

/** The form filled from an earlier request. Times keep their length and time of day; a pickup already past moves
 * to the next day at the same time, so the copy can be sent as it stands. */
function copied(r: BookingRequest, now: number, bidExpiryMin: number): Values {
  const day = 24 * 3600e3
  let pickup = r.appointmentTime ? new Date(r.appointmentTime).getTime() : now + day
  const span = r.deliveryTime && r.appointmentTime ? Math.max(3600e3, new Date(r.deliveryTime).getTime() - new Date(r.appointmentTime).getTime()) : 10 * 3600e3
  while (pickup <= now + 3600e3) pickup += day
  return {
    bookingTypeCode: r.bookingTypeCode ?? '',
    originBranchCode: r.originBranchCode ?? '', destinationBranchCode: r.destinationBranchCode ?? '', vehicleTypeCode: r.vehicleTypeCode ?? '',
    baseRate: r.baseRate ? r.baseRate.replace(/\.00$/, '') : '', customerCode: r.customerCode ?? '',
    appointmentTime: localInput(pickup), deliveryTime: localInput(pickup + span),
    approvalMode: r.approvalMode ?? 'MANUAL', expiryInMin: String(r.expiryInMin ?? 60), bidExpiryInMin: String(r.bidExpiryInMin ?? bidExpiryMin),
  }
}

export function NewRequestDialog({ onClose, onCreated, copyFrom }: { onClose: () => void; onCreated: (code: string, vendors: number) => void; copyFrom?: BookingRequest }) {
  const { user, branches: assignedBranches } = useAuth()
  const cfg = useBidConfig().data
  const bookingTypes = useBookingTypes(true, can(user?.role, 'booking_types:read'))
  const branches = useBranches()
  const customers = useCustomers()
  const types = useVehicleTypes()
  const create = useCreateRequest()
  const [failure, setFailure] = useState<string | null>(null)
  const start = useMemo(() => Date.now(), [])
  const form = useForm<Values>({
    resolver: zodResolver(schema),
    defaultValues: copyFrom ? copied(copyFrom, start, cfg?.bidExpiryMin ?? 15) : {
      bookingTypeCode: '',
      originBranchCode: '', destinationBranchCode: '', vehicleTypeCode: '', baseRate: '', customerCode: '',
      appointmentTime: localInput(start + 24 * 3600e3), deliveryTime: localInput(start + 34 * 3600e3),
      approvalMode: 'MANUAL', expiryInMin: String(cfg?.requestExpiryMin ?? 60), bidExpiryInMin: String(cfg?.bidExpiryMin ?? 15),
    },
  })
  const { errors, isSubmitting } = form.formState
  // Warn when the request closes before every priority group on the lane can be asked.
  const bookingTypeCode = form.watch('bookingTypeCode')
  const selectedType = bookingTypes.data?.find((type) => type.code === bookingTypeCode)
  const lane = useLanePriorities(form.watch('originBranchCode'), form.watch('destinationBranchCode'), form.watch('vehicleTypeCode'), can(user?.role, 'bid_priorities:read'))
  const responseMode = selectedType ? selectedType.allowVendorBidding ? 'ACCEPT_WITH_RATE' : 'ACCEPT_ONLY' : cfg?.bidMode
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
    if (v.bookingTypeCode && !selectedType) {
      form.setError('bookingTypeCode', { message: 'Choose an available booking config or System defaults.' })
      return
    }
    try {
      const r = await create.mutateAsync({
        originBranchCode: v.originBranchCode, destinationBranchCode: v.destinationBranchCode, customerCode: v.customerCode,
        vehicleTypeCode: v.vehicleTypeCode, baseRate: toRate(v.baseRate)!,
        ...(selectedType ? { bookingTypeCode: selectedType.code } : {}),
        approvalMode: v.approvalMode as ApprovalMode, expiryInMin: Number(v.expiryInMin), bidExpiryInMin: Number(v.bidExpiryInMin),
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
        <Field id="nr-booking-type" label="Booking config" error={errors.bookingTypeCode?.message}>
          <select className={selectClass} {...form.register('bookingTypeCode', {
            onChange: (e) => {
              const config = bookingTypes.data?.find((item) => item.code === e.target.value)
              // The config's own defaults fill the form; the user can still change them for this request.
              const approval = config?.approvalMode ?? 'MANUAL'
              form.setValue('approvalMode', config && !config.allowVendorBidding && approval === 'AUTO_LOWEST_RATE' ? 'MANUAL' : approval)
              form.setValue('expiryInMin', String(config?.requestExpiryMin ?? cfg?.requestExpiryMin ?? 60))
              form.setValue('bidExpiryInMin', String(config?.bidExpiryMin ?? cfg?.bidExpiryMin ?? 15))
            },
          })}>
            <option value="">System defaults</option>
            {bookingTypeCode && !selectedType && <option value={bookingTypeCode} disabled>{copyFrom?.bookingTypeName ?? bookingTypeCode} (unavailable)</option>}
            {bookingTypes.data?.map((type) => <option key={type.code} value={type.code}>{type.name}</option>)}
          </select>
        </Field>
        {bookingTypes.isError && <Note tone="error">Booking configs could not be loaded.</Note>}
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
        {responseMode && (
          <Note>
            {selectedType
              ? [selectedType.allowVendorBidding
                ? `Vendors can submit and update their own rates${selectedType.maxBidResponses ? `; up to ${selectedType.maxBidResponses} can accept` : ''}.`
                : 'Vendors can accept or decline the fixed-rate offer.',
                selectedType.vehicleDetailsRequired === false ? 'The booking is confirmed at approval, with no vehicle details step.'
                  : selectedType.vehicleDetailsDueHours ? `Vehicle details are due ${selectedType.vehicleDetailsDueHours} h after approval.` : ''].join(' ').trim()
              : `System response mode: ${MODE_LABEL[responseMode]}.`}
          </Note>
        )}
        <div className="grid gap-4 sm:grid-cols-2">
          <Field id="nr-approval" label="Approval" error={errors.approvalMode?.message}>
            <select className={selectClass} {...form.register('approvalMode')}>
              {(cfg?.approvalModes ?? ['MANUAL'])
                .filter((m) => selectedType?.allowVendorBidding !== false || m !== 'AUTO_LOWEST_RATE')
                .map((m) => <option key={m} value={m}>{APPROVAL_LABEL[m]}</option>)}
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
