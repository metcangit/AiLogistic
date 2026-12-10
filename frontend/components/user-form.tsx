'use client'

import { useForm } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { z } from 'zod'
import { Loader2 } from 'lucide-react'
import { ApiError } from '@/lib/api'
import { canAssignRole, ROLE_LABEL, ROLES, USER_TYPE_LABEL, userTypeFor } from '@/lib/permissions'
import { changedOnly } from '@/lib/form'
import type { CreateUserInput, ManagedUser, Role, UpdateUserInput } from '@/lib/types'
import { Button } from './ui/button'
import { Input } from './ui/input'
import { Field } from './ui/field'
import { Alert } from './ui/alert'
import { SwitchField } from './ui/switch-field'
import { saveErrorMessage } from './query-state'
import { useCarriers } from '@/hooks/use-fleet'
import { selectClass } from './bookings/parts'

const FIELDS = ['full_name', 'username', 'email', 'role', 'password', 'is_active', 'userType', 'carrierCode', 'phone', 'licenseNumber'] as const
type FieldName = (typeof FIELDS)[number]

const bytes = (s: string) => new TextEncoder().encode(s).length

function makeSchema(creating: boolean) {
  return z.object({
    full_name: z.string().trim().min(1, 'Enter the person’s full name'),
    username: z
      .string()
      .trim()
      .regex(/^[a-z0-9._-]{3,30}$/, 'Use 3 to 30 lowercase letters, digits, periods, underscores or hyphens'),
    email: z.string().trim().email('Enter a valid email address'),
    role: z.enum(['admin', 'manager', 'dispatcher', 'driver', 'customer', 'vendor']),
    password: z
      .string()
      .refine((p) => (creating ? p.length > 0 : true), 'Set a password')
      .refine((p) => p === '' || p.length >= 10, 'Use at least 10 characters')
      .refine((p) => bytes(p) <= 72, 'Keep the password under 72 bytes'),
    is_active: z.boolean(),
    userType: z.enum(['OFFICE_STAFF', 'FIELD_EXECUTIVE', 'VENDOR', 'CUSTOMER']),
    carrierCode: z.string(),
    phone: z.string(),
    licenseNumber: z.string(),
  })
    // A vendor answers bids for one carrier, and the API requires it.
    .refine((v) => v.role !== 'vendor' || v.carrierCode !== '', { path: ['carrierCode'], message: 'Choose the carrier this vendor works for' })
}
type Values = z.infer<ReturnType<typeof makeSchema>>

export function UserForm({
  user,
  initial,
  actorRole,
  isSelf,
  submitLabel,
  onSubmit,
  onCancel,
}: {
  user?: ManagedUser
  /** Starting values for a new user, e.g. from "Add driver account" on a carrier page. */
  initial?: { role?: Role; carrierCode?: string }
  actorRole: Role
  isSelf?: boolean
  submitLabel: string
  onSubmit: (input: CreateUserInput | UpdateUserInput) => Promise<unknown>
  onCancel?: () => void
}) {
  const creating = !user
  const form = useForm<Values>({
    resolver: zodResolver(makeSchema(creating)),
    defaultValues: {
      full_name: user?.full_name ?? '',
      username: user?.username ?? '',
      email: user?.email ?? '',
      role: user?.role ?? initial?.role ?? 'customer',
      password: '',
      is_active: user?.is_active ?? true,
      userType: user?.userType ?? userTypeFor(user?.role ?? initial?.role ?? 'customer'),
      carrierCode: user?.carrierCode ?? initial?.carrierCode ?? '',
      phone: user?.phone ?? '',
      licenseNumber: user?.licenseNumber ?? '',
    },
  })
  const role = form.watch('role')
  const vendor = role === 'vendor'
  const executive = userTypeFor(role) === 'FIELD_EXECUTIVE'
  // Vendors need a carrier; a driver (field executive) may drive for one.
  const hasCarrier = vendor || role === 'driver' || executive
  const carriers = useCarriers(hasCarrier)
  const { errors, isSubmitting, isDirty, dirtyFields } = form.formState
  const roles = ROLES.filter((r) => canAssignRole(actorRole, r) || r === user?.role)

  async function submit(values: Values) {
    // The user type always follows the role (the API refuses any other pair), so derive it here.
    const clean = { ...values, userType: userTypeFor(values.role as Role), full_name: values.full_name.trim(), username: values.username.trim(), email: values.email.trim() }
    try {
      const { carrierCode, phone, licenseNumber, ...rest } = clean
      if (creating) {
        const { is_active: _ignored, ...input } = rest
        await onSubmit({
          ...input,
          ...(hasCarrier && carrierCode ? { carrierCode } : {}),
          ...(phone.trim() ? { phone: phone.trim() } : {}),
          ...(executive && licenseNumber.trim() ? { licenseNumber: licenseNumber.trim() } : {}),
        })
      } else {
        // No userType on edits: a role change moves the type on the server.
        const { userType: _type, ...editable } = rest
        const input: UpdateUserInput = changedOnly(editable, dirtyFields)
        if (!input.password) delete input.password
        // Send the carrier with a change to it, or with a change that makes the account able to hold one.
        if (hasCarrier && (dirtyFields.carrierCode || dirtyFields.role)) input.carrierCode = carrierCode || null
        if (dirtyFields.phone) input.phone = phone.trim()
        if (dirtyFields.licenseNumber) input.licenseNumber = licenseNumber.trim()
        await onSubmit(input)
      }
      form.reset({ ...values, password: '' })
    } catch (e) {
      // User errors read "field: message"; show them next to the field when we can.
      const m = e instanceof ApiError ? /^(\w+): (.+)$/.exec(e.message) : null
      if (m && (FIELDS as readonly string[]).includes(m[1])) {
        form.setError(m[1] as FieldName, { message: m[2].charAt(0).toUpperCase() + m[2].slice(1) })
      } else if (e instanceof ApiError && e.status === 409) {
        form.setError('root', { message: 'That username or email is already used by another account.' })
      } else {
        form.setError('root', { message: saveErrorMessage(e) })
      }
    }
  }

  return (
    <form onSubmit={form.handleSubmit(submit)} noValidate className="grid gap-4">
      {errors.root && <Alert>{errors.root.message}</Alert>}
      <Field id="user-full-name" label="Full name" error={errors.full_name?.message}>
        <Input autoComplete="off" {...form.register('full_name')} />
      </Field>
      <div className="grid gap-4 sm:grid-cols-2">
        <Field id="user-username" label="Username" hint="Shown in change history." error={errors.username?.message}>
          <Input autoComplete="off" autoCapitalize="none" spellCheck={false} {...form.register('username')} />
        </Field>
        <Field id="user-email" label="Email" hint="Used to sign in." error={errors.email?.message}>
          <Input type="email" autoComplete="off" {...form.register('email')} />
        </Field>
      </div>
      <div className="grid gap-4 sm:grid-cols-2">
        <Field
          id="user-role"
          label="Role"
          hint={isSelf ? 'You can’t change your own role.' : 'You can give roles up to your own.'}
          error={errors.role?.message}
        >
          <select
            disabled={isSelf}
            className="flex h-9 w-full rounded-md border border-input bg-card px-3 text-sm focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring disabled:opacity-60"
            {...form.register('role')}
          >
            {roles.map((r) => (
              <option key={r} value={r}>{ROLE_LABEL[r]}</option>
            ))}
          </select>
        </Field>
        <Field
          id="user-password"
          label={creating ? 'Password' : 'New password'}
          hint={creating ? 'At least 10 characters. Share it with the person securely.' : 'Leave empty to keep the current password.'}
          error={errors.password?.message}
        >
          <Input type="password" autoComplete="new-password" {...form.register('password')} />
        </Field>
      </div>
      <div className="grid gap-4 sm:grid-cols-2">
        {/* The type follows the role (driver: field executive, vendor, customer, everyone else: office staff); the API refuses any other pair. */}
        <Field id="user-type" label="User type" hint="Set by the role. Drivers are field executives." error={errors.userType?.message}>
          <Input readOnly tabIndex={-1} className="bg-muted/40" value={USER_TYPE_LABEL[userTypeFor(form.watch('role') as Role)]} />
        </Field>
        <Field id="user-phone" label="Phone (optional)" error={errors.phone?.message}>
          <Input type="tel" autoComplete="off" {...form.register('phone')} />
        </Field>
        {/* Mounted once the carriers are loaded, so a preset carrier shows as selected. */}
        {hasCarrier && !carriers.isPending && (
          <Field id="user-carrier" label={vendor ? 'Carrier' : 'Carrier (optional)'} hint={vendor ? 'The vendor answers booking bids for this carrier.' : 'The carrier this person drives for.'} error={errors.carrierCode?.message}>
            <select className={selectClass} {...form.register('carrierCode')}>
              <option value="">{vendor ? 'Choose a carrier' : 'No carrier'}</option>
              {(carriers.data ?? []).filter((c) => c.isActive !== false || c.code === user?.carrierCode).map((c) => (
                <option key={c.code} value={c.code}>{c.name}</option>
              ))}
            </select>
          </Field>
        )}
        {executive && (
          <Field id="user-licence" label="Licence number (optional)" error={errors.licenseNumber?.message}>
            <Input autoComplete="off" {...form.register('licenseNumber')} />
          </Field>
        )}
      </div>
      {!creating && (
        <SwitchField
          id="user-active"
          label="Active"
          hint={isSelf ? 'You can’t deactivate your own account.' : 'Inactive users can’t sign in. Their sessions end.'}
          disabled={isSelf}
          {...form.register('is_active')}
        />
      )}
      <div className="flex gap-2 pt-1">
        <Button type="submit" disabled={isSubmitting || (!creating && !isDirty)}>
          {isSubmitting && <Loader2 className="animate-spin" />}
          {submitLabel}
        </Button>
        {onCancel && (
          <Button type="button" variant="outline" onClick={onCancel}>Cancel</Button>
        )}
      </div>
    </form>
  )
}
