'use client'

import type { ClipboardEvent } from 'react'
import { useForm } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { z } from 'zod'
import { Loader2 } from 'lucide-react'
import type { Branch, BranchInput, City } from '@/lib/types'
import { blankToNull, changedOnly } from '@/lib/form'
import { Button } from './ui/button'
import { Input } from './ui/input'
import { Field } from './ui/field'
import { Alert } from './ui/alert'
import { SwitchField } from './ui/switch-field'
import { saveErrorMessage } from './query-state'

const TIMEZONES = [
  'Asia/Kolkata', 'Asia/Dubai', 'Asia/Singapore', 'Asia/Kathmandu', 'Asia/Dhaka',
  'Europe/London', 'Europe/Berlin', 'America/New_York', 'America/Chicago', 'America/Los_Angeles',
  'America/Mexico_City', 'UTC',
]

function isTimezone(tz: string) {
  try {
    new Intl.DateTimeFormat('en', { timeZone: tz })
    return true
  } catch {
    return false
  }
}

const inRange = (v: string, max: number) => /^-?\d{1,3}(\.\d+)?$/.test(v) && Math.abs(Number(v)) <= max
const coord = (v: string) => (v.trim() === '' ? null : Math.round(Number(v) * 1e6) / 1e6)
/** "28.5319, 77.2713" as copied from Google Maps. */
const PAIR = /^\s*(-?\d{1,3}(?:\.\d+)?)\s*,\s*(-?\d{1,3}(?:\.\d+)?)\s*$/

const schema = z.object({
  name: z.string().trim().min(1, 'Enter the branch name').max(120, 'Keep the name under 120 characters'),
  cityCode: z.string().regex(/^CTY-\d{6,}$/, 'Choose a city'),
  timezone: z
    .string()
    .trim()
    .min(1, 'Enter a timezone')
    .refine((tz) => tz !== 'Local' && isTimezone(tz), 'Use a timezone name like Asia/Kolkata'),
  contactName: z.string().trim().max(120),
  contactPhone: z
    .string()
    .trim()
    .refine((v) => v === '' || /^[+\d][\d\s()-]{5,19}$/.test(v), 'Enter a phone number with digits only, e.g. +91 98765 43210'),
  contactEmail: z
    .string()
    .trim()
    .refine((v) => v === '' || z.string().email().safeParse(v).success, 'Enter a valid email address'),
  latitude: z.string().trim().refine((v) => v === '' || inRange(v, 90), 'Enter a latitude between -90 and 90, e.g. 28.5319'),
  longitude: z.string().trim().refine((v) => v === '' || inRange(v, 180), 'Enter a longitude between -180 and 180, e.g. 77.2713'),
  isActive: z.boolean(),
}).refine((v) => (v.latitude.trim() === '') === (v.longitude.trim() === ''), {
  path: ['longitude'], message: 'Enter both latitude and longitude, or leave both empty',
})
type Values = z.infer<typeof schema>

export function BranchForm({
  branch,
  defaultCity,
  cities,
  submitLabel,
  onSubmit,
  onCancel,
}: {
  branch?: Branch
  /** Preselected city when adding a branch from a city's page. */
  defaultCity?: string
  cities: City[]
  submitLabel: string
  onSubmit: (input: BranchInput) => Promise<unknown>
  onCancel?: () => void
}) {
  const form = useForm<Values>({
    resolver: zodResolver(schema),
    defaultValues: {
      name: branch?.name ?? '',
      cityCode: branch?.cityCode ?? defaultCity ?? '',
      timezone: branch?.timezone ?? 'Asia/Kolkata',
      contactName: branch?.contactName ?? '',
      contactPhone: branch?.contactPhone ?? '',
      contactEmail: branch?.contactEmail ?? '',
      latitude: branch?.latitude != null ? String(branch.latitude) : '',
      longitude: branch?.longitude != null ? String(branch.longitude) : '',
      isActive: branch ? branch.isActive !== false : true,
    },
  })
  const { errors, isSubmitting, isDirty, dirtyFields } = form.formState
  const lat = form.watch('latitude'), lng = form.watch('longitude')
  const mapLink = lat && lng && inRange(lat.trim(), 90) && inRange(lng.trim(), 180)
    ? `https://www.google.com/maps?q=${lat.trim()},${lng.trim()}` : null
  // Pasting "28.5319, 77.2713" (as Google Maps copies it) into either box fills both.
  const pastePair = (e: ClipboardEvent<HTMLInputElement>) => {
    const m = e.clipboardData.getData('text').match(PAIR)
    if (!m) return
    e.preventDefault()
    form.setValue('latitude', m[1], { shouldDirty: true, shouldValidate: true })
    form.setValue('longitude', m[2], { shouldDirty: true, shouldValidate: true })
    form.clearErrors(['latitude', 'longitude'])
  }

  // The API only accepts active cities; keep the branch's current city listed even if it was deactivated.
  const options = cities
    .filter((c) => c.isActive !== false || c.code === branch?.cityCode)
    .sort((a, b) => (a.name ?? '').localeCompare(b.name ?? ''))

  async function submit(values: Values) {
    const input: BranchInput = {
      name: blankToNull(values.name),
      cityCode: values.cityCode,
      timezone: values.timezone.trim(),
      contactName: blankToNull(values.contactName),
      contactPhone: blankToNull(values.contactPhone),
      contactEmail: blankToNull(values.contactEmail),
      latitude: coord(values.latitude),
      longitude: coord(values.longitude),
      isActive: values.isActive,
    }
    try {
      // Latitude and longitude are saved as a pair.
      const dirty = dirtyFields.latitude || dirtyFields.longitude ? { ...dirtyFields, latitude: true, longitude: true } : dirtyFields
      await onSubmit(branch ? changedOnly(input, dirty) : input)
      form.reset(values)
    } catch (e) {
      form.setError('root', { message: saveErrorMessage(e) })
    }
  }

  return (
    <form onSubmit={form.handleSubmit(submit)} noValidate className="grid gap-4">
      {errors.root && <Alert>{errors.root.message}</Alert>}
      <Field id="branch-name" label="Name" error={errors.name?.message}>
        <Input autoComplete="off" {...form.register('name')} />
      </Field>
      <div className="grid gap-4 sm:grid-cols-2">
        <Field
          id="branch-city"
          label="City"
          hint={options.length === 0 ? 'Add an active city first.' : undefined}
          error={errors.cityCode?.message}
        >
          <select
            className="flex h-9 w-full rounded-md border border-input bg-card px-3 text-sm focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring aria-invalid:border-destructive"
            {...form.register('cityCode')}
          >
            <option value="">Choose a city</option>
            {options.map((c) => (
              <option key={c.code} value={c.code}>
                {[c.name ?? c.code, c.state].filter(Boolean).join(', ')}
                {c.isActive === false ? ' (inactive)' : ''}
              </option>
            ))}
          </select>
        </Field>
        <Field id="branch-tz" label="Timezone" hint="Used for this branch’s local times." error={errors.timezone?.message}>
          <Input list="tz-options" autoComplete="off" {...form.register('timezone')} />
        </Field>
        <datalist id="tz-options">
          {TIMEZONES.map((tz) => (
            <option key={tz} value={tz} />
          ))}
        </datalist>
      </div>

      <fieldset className="grid gap-4 rounded-md border p-4">
        <legend className="px-1 text-sm font-medium">Branch contact</legend>
        <Field id="branch-contact-name" label="Name" error={errors.contactName?.message}>
          <Input autoComplete="off" {...form.register('contactName')} />
        </Field>
        <div className="grid gap-4 sm:grid-cols-2">
          <Field id="branch-contact-phone" label="Phone" error={errors.contactPhone?.message}>
            <Input type="tel" autoComplete="off" {...form.register('contactPhone')} />
          </Field>
          <Field id="branch-contact-email" label="Email" error={errors.contactEmail?.message}>
            <Input type="email" autoComplete="off" {...form.register('contactEmail')} />
          </Field>
        </div>
      </fieldset>

      <fieldset className="grid gap-4 rounded-md border p-4">
        <legend className="px-1 text-sm font-medium">Location (optional)</legend>
        <div className="grid gap-4 sm:grid-cols-2">
          <Field id="branch-lat" label="Latitude" error={errors.latitude?.message}>
            <Input inputMode="decimal" placeholder="e.g. 28.5319" autoComplete="off" {...form.register('latitude')} onPaste={pastePair} />
          </Field>
          <Field id="branch-lng" label="Longitude" error={errors.longitude?.message}>
            <Input inputMode="decimal" placeholder="e.g. 77.2713" autoComplete="off" {...form.register('longitude')} onPaste={pastePair} />
          </Field>
        </div>
        <p className="text-xs text-muted-foreground">
          In Google Maps, right-click the branch and click the numbers at the top to copy them, then paste here: both boxes fill in.
          {mapLink && <> <a href={mapLink} target="_blank" rel="noreferrer" className="text-primary hover:underline">Check on the map</a></>}
        </p>
      </fieldset>

      <SwitchField id="branch-active" label="Active" hint="Inactive branches stay on record but are marked out of service." {...form.register('isActive')} />

      <div className="flex gap-2 pt-1">
        <Button type="submit" disabled={isSubmitting || (!!branch && !isDirty)}>
          {isSubmitting && <Loader2 className="animate-spin" />}
          {submitLabel}
        </Button>
        {onCancel && (
          <Button type="button" variant="outline" onClick={onCancel}>
            Cancel
          </Button>
        )}
      </div>
    </form>
  )
}
