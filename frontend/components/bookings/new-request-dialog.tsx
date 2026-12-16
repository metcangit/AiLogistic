'use client'

import { useMemo, useState } from 'react'
import { useForm } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { z } from 'zod'
import { Loader2 } from 'lucide-react'
import { ApiError } from '@/lib/api'
import { localInput, MODE_LABEL, toRate, type BookingRequest } from '@/lib/bookings'
import { useBidConfig, useCreateRequest, useCustomers, useVehicleTypes } from '@/hooks/use-bookings'
import { supportsBidding, useBookingTypes } from '@/hooks/use-booking-types'
import { useBranches } from '@/hooks/use-locations'
import { useCriteria, useLanePriorities } from '@/hooks/use-priorities'
import { useAuth } from '@/lib/auth'
import { can } from '@/lib/permissions'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Field } from '@/components/ui/field'
import { SwitchField } from '@/components/ui/switch-field'
import { Dialog, Note, problem, selectClass } from './parts'

const schema = z
  .object({
    bookingTypeCode: z.string(),
    originBranchCode: z.string().min(1, 'Choose the origin branch'),
    destinationBranchCode: z.string().min(1, 'Choose the destination branch'),
    vehicleTypeCode: z.string().min(1, 'Choose a vehicle type'),
    baseRate: z.string().refine((v) => toRate(v) != null, 'Enter a base rate above zero, with at most two decimals'),
    customer: z.string().trim().min(1, 'Enter the customer').max(120, 'Keep the customer name under 120 characters'),
    specialInstructions: z.string().max(1000, 'Keep the instructions under 1000 characters'),
    appointmentTime: z.string().min(1, 'Set the appointment time'),
    deliveryTime: z.string().min(1, 'Set the delivery time'),
    expiryInMin: z.string(),
    bidExpiryInMin: z.string(),
  })
  // Left empty, the server uses its defaults (60 and 15 minutes unless configured otherwise).
  .refine((v) => v.expiryInMin.trim() === '' || (/^[1-9]\d*$/.test(v.expiryInMin.trim()) && Number(v.expiryInMin) <= 10080),
    { path: ['expiryInMin'], message: 'Enter a whole number between 1 and 10080' })
  .refine((v) => v.bidExpiryInMin.trim() === '' || (/^[1-9]\d*$/.test(v.bidExpiryInMin.trim()) && Number(v.bidExpiryInMin) <= 10080),
    { path: ['bidExpiryInMin'], message: 'Enter a whole number between 1 and 10080' })
  .refine((v) => !v.appointmentTime || new Date(v.appointmentTime).getTime() > Date.now(), { path: ['appointmentTime'], message: 'Must be in the future' })
  .refine((v) => new Date(v.deliveryTime) > new Date(v.appointmentTime), { path: ['deliveryTime'], message: 'Must be after the appointment time' })
type Values = z.infer<typeof schema>

const FIELDS = ['bookingTypeCode', 'originBranchCode', 'destinationBranchCode', 'vehicleTypeCode', 'baseRate', 'customer', 'specialInstructions', 'appointmentTime', 'deliveryTime', 'expiryInMin', 'bidExpiryInMin'] as const

/** The form filled from an earlier request. Times keep their length and time of day; a pickup already past moves
 * to the next day at the same time, so the copy can be sent as it stands. */
function copied(r: BookingRequest, now: number, bidExpiryMin: number): Omit<Values, 'bookingTypeCode'> {
  const day = 24 * 3600e3
  let pickup = r.appointmentTime ? new Date(r.appointmentTime).getTime() : now + day
  const span = r.deliveryTime && r.appointmentTime ? Math.max(3600e3, new Date(r.deliveryTime).getTime() - new Date(r.appointmentTime).getTime()) : 10 * 3600e3
  while (pickup <= now + 3600e3) pickup += day
  return {
    originBranchCode: r.originBranchCode ?? '', destinationBranchCode: r.destinationBranchCode ?? '', vehicleTypeCode: r.vehicleTypeCode ?? '',
    baseRate: r.baseRate ? r.baseRate.replace(/\.00$/, '') : '', customer: r.customerName ?? '', specialInstructions: r.specialInstructions ?? '',
    appointmentTime: localInput(pickup), deliveryTime: localInput(pickup + span),
    expiryInMin: String(r.expiryInMin ?? 60), bidExpiryInMin: String(r.bidExpiryInMin ?? bidExpiryMin),
  }
}

export function NewRequestDialog({ onClose, onCreated, copyFrom }: { onClose: () => void; onCreated: (request: BookingRequest) => void; copyFrom?: BookingRequest }) {
  const { user, branches: assignedBranches } = useAuth()
  const cfg = useBidConfig().data
  const canReadBookingTypes = can(user?.role, 'booking_types:read')
  const bookingTypes = useBookingTypes(true, canReadBookingTypes)
  const branches = useBranches()
  const customers = useCustomers()
  const types = useVehicleTypes()
  const create = useCreateRequest()
  const [failure, setFailure] = useState<string | null>(null)
  const [biddingOverride, setBiddingOverride] = useState(() => {
    if (copyFrom?.bidMode) return copyFrom.bidMode === 'ACCEPT_WITH_RATE'
    return copyFrom?.supportBidding ?? undefined
  })
  const start = useMemo(() => Date.now(), [])
  const form = useForm<Values>({
    resolver: zodResolver(schema),
    defaultValues: {
      bookingTypeCode: canReadBookingTypes ? copyFrom?.bookingTypeCode ?? '' : '',
      ...(copyFrom ? copied(copyFrom, start, cfg?.bidExpiryMin ?? 15) : {
        originBranchCode: '', destinationBranchCode: '', vehicleTypeCode: '', baseRate: '', customer: '', specialInstructions: '',
        appointmentTime: localInput(start + 24 * 3600e3), deliveryTime: localInput(start + 34 * 3600e3),
        expiryInMin: '', bidExpiryInMin: '',
      }),
    },
  })
  const { errors, isSubmitting } = form.formState
  const bookingTypeCode = form.watch('bookingTypeCode')
  const selectedBookingType = bookingTypes.data?.find((type) => type.code === bookingTypeCode)
  const bidding = biddingOverride ?? (selectedBookingType ? supportsBidding(selectedBookingType) : true)
  // Warn when the request closes before every priority group on the lane can be asked.
  const canReadPriorities = can(user?.role, 'bid_priorities:read')
  const criteria = useCriteria(canReadPriorities)
  const tiered = cfg?.broadcastMode !== 'ALL_AT_ONCE' && criteria.data?.some(c => c.criteriaType === 'PRIORITY_ORDER' && c.isActive !== false)
  const lane = useLanePriorities(form.watch('originBranchCode'), form.watch('destinationBranchCode'), form.watch('vehicleTypeCode'), !!tiered)
  const groups = new Set((lane.data ?? []).filter((p) => p.isActive !== false).map((p) => p.priority)).size
  const defaultRequestMin = cfg?.requestExpiryMin ?? 60, defaultBidMin = cfg?.bidExpiryMin ?? 15
  const requestMin = Number(form.watch('expiryInMin')) || defaultRequestMin
  const bidMin = Number(form.watch('bidExpiryInMin')) || defaultBidMin
  const reachable = bidMin > 0 ? Math.ceil(requestMin / bidMin) : groups
  const activeBranches = (branches.data ?? []).filter((b) => b.isActive === true)
  const isDispatcher = user?.role === 'dispatcher'
  const originBranches = isDispatcher
    ? activeBranches.filter((b) => assignedBranches.some((assigned) => assigned.code === b.code))
    : activeBranches
  const activeTypes = (types.data ?? []).filter((t) => t.isActive !== false)

  const account = (name: string) => {
    const n = name.trim().toLowerCase()
    return (customers.data ?? []).find((c) => (c.name ?? '').trim().toLowerCase() === n)
  }

  const typedCustomer = form.watch('customer') ?? ''
  const customerHint = !typedCustomer.trim() ? 'Pick a customer account from the list or type any name.'
    : account(typedCustomer) ? 'Customer account.' : 'No account with this name: it is saved as typed.'

  async function submit(v: Values) {
    setFailure(null)
    if (v.bookingTypeCode && !selectedBookingType) {
      form.setError('bookingTypeCode', { message: 'Choose an available booking config or System defaults.' })
      return
    }
    try {
      const r = await create.mutateAsync({
        originBranchCode: v.originBranchCode, destinationBranchCode: v.destinationBranchCode,
        // A name that matches a customer account uses the account; any other name is kept as typed.
        ...(account(v.customer) ? { customerCode: account(v.customer)!.code } : { customerName: v.customer.trim() }),
        ...(v.specialInstructions.trim() ? { specialInstructions: v.specialInstructions.trim() } : {}),
        vehicleTypeCode: v.vehicleTypeCode, baseRate: toRate(v.baseRate)!,
        ...(selectedBookingType ? { bookingTypeCode: selectedBookingType.code } : {}),
        supportBidding: selectedBookingType ? biddingOverride : bidding,
        ...(v.expiryInMin.trim() ? { expiryInMin: Number(v.expiryInMin) } : {}),
        ...(v.bidExpiryInMin.trim() ? { bidExpiryInMin: Number(v.bidExpiryInMin) } : {}),
        appointmentTime: new Date(v.appointmentTime).toISOString(), deliveryTime: new Date(v.deliveryTime).toISOString(),
      })
      onCreated(r)
    } catch (e) {
      // Field errors come back keyed by field name; show them in place.
      const details = e instanceof ApiError ? e.details : undefined
      let placed = false
      // The API names the customer field customerCode or customerName; the form has one box.
      const fromApi = (f: string) => details?.[f] ?? (f === 'customer' ? details?.customerCode ?? details?.customerName : undefined)
      for (const f of FIELDS) {
        if (details && typeof fromApi(f) === 'string') {
          form.setError(f, { message: String(fromApi(f)).replace(/^./, (c) => c.toUpperCase()) })
          placed = true
        }
      }
      if (typeof details?.approvalMode === 'string') setFailure(details.approvalMode.replace(/^./, (c) => c.toUpperCase()))
      else if (!placed) setFailure(problem(e))
    }
  }

  const opts = (list: { code: string; name?: string | null }[], placeholder: string) => (
    <><option value="">{placeholder}</option>{list.map((x) => <option key={x.code} value={x.code}>{x.name ?? x.code}</option>)}</>
  )

  return (
    <Dialog title={copyFrom ? `New booking request (copy of ${copyFrom.code})` : 'New booking request'} onClose={onClose}>
      <form onSubmit={form.handleSubmit(submit)} noValidate className="grid gap-4">
        {failure && <Note tone="error">{failure}</Note>}
        {canReadBookingTypes && (
          <Field id="nr-booking-type" label="Booking config" error={errors.bookingTypeCode?.message}>
            <select className={selectClass} value={bookingTypeCode} disabled={bookingTypes.isPending || isSubmitting}
              {...form.register('bookingTypeCode', { onChange: () => setBiddingOverride(undefined) })}>
              <option value="">System defaults</option>
              {bookingTypeCode && !selectedBookingType && (
                <option value={bookingTypeCode} disabled>
                  {copyFrom?.bookingTypeName ?? bookingTypeCode} ({bookingTypes.isPending ? 'loading' : 'unavailable'})
                </option>
              )}
              {bookingTypes.data?.map((type) => <option value={type.code} key={type.code}>{type.name}</option>)}
            </select>
          </Field>
        )}
        {canReadBookingTypes && bookingTypes.isError && (
          <Note tone="error">Booking configs could not be loaded. You can still use System defaults.</Note>
        )}
        <SwitchField id="nr-support-bidding" label="Support bidding" aria-label="Support bidding"
          hint={bidding
            ? `${MODE_LABEL.ACCEPT_WITH_RATE} · Vendors can submit their own rate.`
            : `${MODE_LABEL.ACCEPT_ONLY} · Vendors can accept or reject the fixed rate.`}
          checked={bidding} disabled={isSubmitting} onChange={(event) => setBiddingOverride(event.target.checked)} />
        <div className="grid gap-4 sm:grid-cols-2">
          <Field id="nr-origin" label="Origin branch" hint={isDispatcher ? 'Choose one of your active assigned branches.' : undefined} error={errors.originBranchCode?.message}>
            <select className={selectClass} {...form.register('originBranchCode')}>{opts(originBranches, 'Choose a branch')}</select>
          </Field>
          <Field id="nr-dest" label="Destination branch" error={errors.destinationBranchCode?.message}>
            <select className={selectClass} {...form.register('destinationBranchCode')}>{opts(activeBranches, 'Choose a branch')}</select>
          </Field>
          <Field id="nr-type" label="Vehicle type" hint="The lane and vehicle type determine eligible carriers." error={errors.vehicleTypeCode?.message}>
            <select className={selectClass} {...form.register('vehicleTypeCode')}>{opts(activeTypes, 'Choose a vehicle type')}</select>
          </Field>
          <Field id="nr-rate" label="Base rate (INR)" error={errors.baseRate?.message}>
            <Input inputMode="decimal" placeholder="e.g. 42000" {...form.register('baseRate')} />
          </Field>
          <Field id="nr-appt" label="Appointment time" error={errors.appointmentTime?.message}>
            <Input type="datetime-local" {...form.register('appointmentTime')} />
          </Field>
          <Field id="nr-delivery" label="Delivery time" error={errors.deliveryTime?.message}>
            <Input type="datetime-local" {...form.register('deliveryTime')} />
          </Field>
        </div>
        <Field id="nr-instructions" label="Special instructions (optional)" hint="Every carrier that gets the offer sees this."
          error={errors.specialInstructions?.message}>
          <textarea rows={3} maxLength={1000} placeholder="e.g. Call Mr. Rao 30 minutes before pickup. Fragile goods."
            className="w-full rounded-md border border-input bg-card px-3 py-2 text-sm focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring aria-invalid:border-destructive"
            {...form.register('specialInstructions')} />
        </Field>
        <div className="grid gap-4 sm:grid-cols-2">
          <Field id="nr-expiry" label="Request open for (minutes)" hint={`Left empty: ${defaultRequestMin}.`} error={errors.expiryInMin?.message}>
            <Input type="number" min="1" inputMode="numeric" placeholder={String(defaultRequestMin)} {...form.register('expiryInMin')} />
          </Field>
          <Field id="nr-bid-expiry" label="Each offer open for (minutes)" hint={`Default when blank: ${defaultBidMin}.`} error={errors.bidExpiryInMin?.message}>
            <Input type="number" min="1" inputMode="numeric" placeholder={String(defaultBidMin)} {...form.register('bidExpiryInMin')} />
          </Field>
        </div>
        {tiered && groups > 1 && requestMin > 0 && bidMin > 0 && groups > reachable && (
          <Note tone="error">
            This lane has {groups} priority groups. With {bidMin}-minute offers, only the first {reachable} can be asked before the request closes after {requestMin} minutes.
            Keep the request open for at least {groups * bidMin} minutes, or shorten each offer.
          </Note>
        )}
        {/* Last, as the dispatcher fills it after the trip details. */}
        <Field id="nr-customer" label="Customer" error={errors.customer?.message} hint={customerHint}>
          <Input list="nr-customer-list" autoComplete="off" placeholder="Type a name" {...form.register('customer')} />
        </Field>
        <datalist id="nr-customer-list">
          {(customers.data ?? []).map((c) => <option key={c.code} value={c.name ?? c.code} />)}
        </datalist>
        <div className="flex gap-2 pt-1">
          <Button type="submit" disabled={isSubmitting}>{isSubmitting && <Loader2 className="animate-spin" />}Create and send offers</Button>
          <Button type="button" variant="outline" onClick={onClose}>Cancel</Button>
        </div>
      </form>
    </Dialog>
  )
}
