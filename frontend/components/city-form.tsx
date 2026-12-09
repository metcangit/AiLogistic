'use client'

import { useForm } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { z } from 'zod'
import { Loader2 } from 'lucide-react'
import type { City, CityInput } from '@/lib/types'
import { blankToNull, changedOnly } from '@/lib/form'
import { Button } from './ui/button'
import { Input } from './ui/input'
import { Field } from './ui/field'
import { Alert } from './ui/alert'
import { SwitchField } from './ui/switch-field'
import { saveErrorMessage } from './query-state'

const schema = z.object({
  name: z.string().trim().min(1, 'Enter the city name').max(120, 'Keep the name under 120 characters'),
  state: z.string().trim().max(120, 'Keep the state under 120 characters'),
  country: z.string().trim().max(120, 'Keep the country under 120 characters'),
  is_active: z.boolean(),
})
type Values = z.infer<typeof schema>

export function CityForm({
  city,
  submitLabel,
  onSubmit,
  onCancel,
}: {
  city?: City
  submitLabel: string
  onSubmit: (input: CityInput) => Promise<unknown>
  onCancel?: () => void
}) {
  const form = useForm<Values>({
    resolver: zodResolver(schema),
    defaultValues: {
      name: city?.name ?? '',
      state: city?.state ?? '',
      country: city?.country ?? 'India',
      is_active: city ? city.is_active !== false : true,
    },
  })
  const { errors, isSubmitting, isDirty, dirtyFields } = form.formState

  async function submit(values: Values) {
    const input: CityInput = {
      name: blankToNull(values.name),
      state: blankToNull(values.state),
      country: blankToNull(values.country),
      is_active: values.is_active,
    }
    try {
      await onSubmit(city ? changedOnly(input, dirtyFields) : input)
      form.reset(values)
    } catch (e) {
      form.setError('root', { message: saveErrorMessage(e) })
    }
  }

  return (
    <form onSubmit={form.handleSubmit(submit)} noValidate className="grid gap-4">
      {errors.root && <Alert>{errors.root.message}</Alert>}
      <Field id="city-name" label="Name" error={errors.name?.message}>
        <Input autoComplete="off" {...form.register('name')} />
      </Field>
      <div className="grid gap-4 sm:grid-cols-2">
        <Field id="city-state" label="State" hint="Name and state together must be unique." error={errors.state?.message}>
          <Input autoComplete="off" {...form.register('state')} />
        </Field>
        <Field id="city-country" label="Country" error={errors.country?.message}>
          <Input autoComplete="off" {...form.register('country')} />
        </Field>
      </div>
      <SwitchField
        id="city-active"
        label="Active"
        hint="New branches can only be added to active cities."
        {...form.register('is_active')}
      />
      <div className="flex gap-2 pt-1">
        <Button type="submit" disabled={isSubmitting || (!!city && !isDirty)}>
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
