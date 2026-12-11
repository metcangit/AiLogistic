'use client'

import { useRef, useState, type FormEvent } from 'react'
import { Pencil, Plus } from 'lucide-react'
import { NoAccess, PageHeader } from '@/components/app-shell'
import { Dialog, Note, selectClass } from '@/components/bookings/parts'
import { EmptyRow, Paged, Table } from '@/components/list-toolbar'
import { LoadingRows, QueryError } from '@/components/query-state'
import { StatusBadge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { Field } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import {
  useBookingConfigFields, useBookingTypes, useDeleteBookingConfigField, useSaveBookingConfigField, useSaveBookingType,
  type BookingConfigField, type BookingTypeInput, type RequestDefaults,
} from '@/hooks/use-booking-types'
import { ApiError } from '@/lib/api'
import { useAuth } from '@/lib/auth'
import { can } from '@/lib/permissions'
import { APPROVAL_LABEL, type ApprovalMode, type BidConfig } from '@/lib/bookings'
import { useBidConfig } from '@/hooks/use-bookings'

const empty: BookingTypeInput = { name: '', allowVendorBidding: true, isActive: true, customSettings: {} }

type SettingDialog =
  | { action: 'save'; name: string; code?: string }
  | { action: 'delete'; field: BookingConfigField }

function valueFor(config: BookingTypeInput, field: BookingConfigField) {
  return field.settingKey ? config[field.settingKey] : config.customSettings?.[field.code]
}

export default function BookingTypesPage() {
  const { user } = useAuth()
  const canRead = can(user?.role, 'booking_types:read')
  const canManage = can(user?.role, 'booking_types:manage')
  const list = useBookingTypes(false, canRead)
  const fields = useBookingConfigFields(canRead)
  const save = useSaveBookingType()
  const saveField = useSaveBookingConfigField()
  const deleteField = useDeleteBookingConfigField()
  const [draft, setDraft] = useState<(BookingTypeInput & { code?: string }) | null>(null)
  const nameInput = useRef<HTMLInputElement>(null)
  const [fieldCode, setFieldCode] = useState('')
  const [settingDialog, setSettingDialog] = useState<SettingDialog | null>(null)
  const [notice, setNotice] = useState('')
  const error = save.error instanceof ApiError ? save.error : null
  const nameError = error?.details?.name
  const definitions = fields.data ?? []
  const selectedField = definitions.find(({ code }) => code === fieldCode)
  const selectedCustomField = selectedField && !selectedField.settingKey ? selectedField : null
  const selectedValue = draft && selectedField ? valueFor(draft, selectedField) : undefined
  const settingPending = saveField.isPending || deleteField.isPending
  const system = useBidConfig().data
  const columns = ['Name', 'Vendor rates', 'New requests', 'Status', ...(canManage ? ['Actions'] : [])]

  const openSettingDialog = (dialog: SettingDialog) => {
    saveField.reset()
    deleteField.reset()
    setNotice('')
    setSettingDialog(dialog)
  }

  const start = (value: BookingTypeInput & { code?: string }) => {
    save.reset()
    setNotice('')
    setFieldCode('')
    setSettingDialog(null)
    setDraft({ ...value, customSettings: value.customSettings ?? {} })
    requestAnimationFrame(() => nameInput.current?.focus())
  }

  if (!canRead) return <><PageHeader title="Booking configs" /><NoAccess what="view booking configs" /></>

  function submit(e: FormEvent) {
    e.preventDefault()
    if (!draft || save.isPending || settingPending) return
    save.mutate(draft, { onSuccess: () => { setDraft(null); setNotice('Booking config saved.') } })
  }

  function submitField(e: FormEvent) {
    e.preventDefault()
    if (settingDialog?.action !== 'save' || settingPending) return
    const { code, name } = settingDialog
    if (!name.trim()) return
    saveField.mutate({ code, name: name.trim() }, {
      onSuccess: (field) => {
        setFieldCode(field.code)
        setSettingDialog(null)
        setNotice(code ? 'Setting renamed.' : 'Setting added. Choose Yes or No to use it in this config.')
      },
    })
  }

  function confirmDeleteField() {
    if (settingDialog?.action !== 'delete' || settingPending) return
    const { code } = settingDialog.field
    deleteField.mutate(code, {
      onSuccess: () => {
        removeValue(code)
        setFieldCode('')
        setSettingDialog(null)
        setNotice('Setting deleted.')
      },
    })
  }

  function changeValue(field: BookingConfigField, value: boolean) {
    if (!draft) return
    if (field.settingKey) {
      setDraft({ ...draft, [field.settingKey]: value })
      return
    }
    setDraft({ ...draft, customSettings: { ...draft.customSettings, [field.code]: value } })
  }

  function removeValue(code: string) {
    if (!draft) return
    const customSettings = { ...draft.customSettings }
    delete customSettings[code]
    setDraft({ ...draft, customSettings })
  }

  return <>
    <PageHeader title="Booking configs" actions={canManage && (
      <Button onClick={() => start(empty)} disabled={save.isPending || settingPending}><Plus /> Add config</Button>
    )} />
    {notice && <Note tone="good">{notice}</Note>}
    {draft && (
      <Card className="mb-4 max-w-2xl"><CardContent className="grid gap-4">
        <h2 className="font-semibold">{draft.code ? 'Edit booking config' : 'New booking config'}</h2>
        {save.isError && <Note tone="error">{error?.message ?? 'Could not save the booking config.'}</Note>}
        <form onSubmit={submit} className="grid gap-4">
          <Field id="name" label="Name" error={typeof nameError === 'string' ? nameError : undefined}>
            <Input ref={nameInput} value={draft.name} maxLength={100} required onChange={(e) => setDraft({ ...draft, name: e.target.value })} />
          </Field>
          {fields.isError && <QueryError error={fields.error} what="load booking settings" />}
          <div className="grid gap-3 sm:grid-cols-2">
            <Field id="booking-config-setting" label="Setting">
              <select id="booking-config-setting" className={selectClass} value={fieldCode} disabled={fields.isPending}
                onChange={(e) => setFieldCode(e.target.value)}>
                <option value="">Choose a setting</option>
                {definitions.map((field) => <option key={field.code} value={field.code}>{field.name}</option>)}
              </select>
            </Field>
            <Field id="booking-config-value" label="Value">
              <select id="booking-config-value" className={selectClass} value={selectedValue === undefined ? '' : String(selectedValue)}
                disabled={!selectedField} onChange={(e) => { if (selectedField) changeValue(selectedField, e.target.value === 'true') }}>
                <option value="" disabled>Choose Yes or No</option>
                <option value="true">Yes</option>
                <option value="false">No</option>
              </select>
            </Field>
          </div>
          {selectedCustomField && (
            <div className="flex flex-wrap gap-2">
              <Button type="button" size="sm" variant="outline" disabled={save.isPending} onClick={() => openSettingDialog({
                action: 'save', code: selectedCustomField.code, name: selectedCustomField.name,
              })}>Edit setting</Button>
              <Button type="button" size="sm" variant="outline" disabled={save.isPending} onClick={() => openSettingDialog({
                action: 'delete', field: selectedCustomField,
              })}>Delete setting</Button>
            </div>
          )}
          <dl className="divide-y rounded-md border">
            {definitions.filter((field) => valueFor(draft, field) !== undefined).map((field) => (
              <div key={field.code} className="flex min-h-10 items-center justify-between gap-3 px-3 py-1 text-sm">
                <dt>{field.name}</dt>
                <dd className="flex items-center gap-2">
                  {valueFor(draft, field) ? 'Yes' : 'No'}
                  {!field.settingKey && <Button type="button" size="sm" variant="ghost" aria-label={`Remove ${field.name}`}
                    onClick={() => removeValue(field.code)}>Remove</Button>}
                </dd>
              </div>
            ))}
          </dl>
          <RequestDefaultsFields draft={draft} system={system} onChange={(d) => setDraft({ ...draft, ...d })} />
          <div className="flex flex-wrap gap-2">
            <Button type="submit" disabled={save.isPending || settingPending || !draft.name.trim()}>{save.isPending ? 'Saving…' : 'Save config'}</Button>
            <Button type="button" variant="outline" disabled={save.isPending || settingPending} onClick={() => setDraft(null)}>Cancel</Button>
            <Button type="button" variant="outline" disabled={save.isPending} onClick={() => openSettingDialog({ action: 'save', name: '' })}><Plus /> Add custom setting</Button>
          </div>
        </form>
      </CardContent></Card>
    )}
    {settingDialog?.action === 'save' && (
      <Dialog title={settingDialog.code ? 'Edit custom setting' : 'Add custom setting'} onClose={() => { if (!settingPending) setSettingDialog(null) }}>
        <form onSubmit={submitField} className="grid gap-3">
          <Field id="custom-setting-name" label="Setting name">
            <Input id="custom-setting-name" value={settingDialog.name} maxLength={100} required autoFocus
              onChange={(e) => setSettingDialog({ ...settingDialog, name: e.target.value })} />
          </Field>
          {settingDialog.code && <p className="text-sm text-muted-foreground">The new name appears in every booking config that uses this setting.</p>}
          {saveField.isError && <Note tone="error">{saveField.error.message}</Note>}
          <div className="flex gap-2">
            <Button disabled={settingPending || save.isPending || !settingDialog.name.trim()}>{settingDialog.code ? 'Save setting' : 'Add setting'}</Button>
            <Button type="button" variant="outline" disabled={settingPending} onClick={() => setSettingDialog(null)}>Cancel</Button>
          </div>
        </form>
      </Dialog>
    )}
    {settingDialog?.action === 'delete' && (
      <Dialog title="Delete custom setting" onClose={() => { if (!settingPending) setSettingDialog(null) }}>
        <p className="mb-4 text-sm">Delete “{settingDialog.field.name}” from the settings dropdown?</p>
        {deleteField.isError && <Note tone="error">{deleteField.error.message}</Note>}
        <div className="flex gap-2">
          <Button type="button" variant="outline" autoFocus disabled={settingPending} onClick={() => setSettingDialog(null)}>Cancel</Button>
          <Button type="button" variant="destructive" disabled={settingPending} onClick={confirmDeleteField}>Delete setting</Button>
        </div>
      </Dialog>
    )}
    {list.isPending ? <LoadingRows /> : list.isError ? <QueryError error={list.error} what="view booking configs" /> : (
      <Paged rows={list.data} noun="configs">{(pageRows) => (
      <Table head={columns}>
        {list.data.length === 0 && <EmptyRow cols={columns.length}>No booking configs available.</EmptyRow>}
        {pageRows.map((config) => (
          <tr key={config.code} className="hover:bg-muted/40">
            <td className="px-4 py-3">
              <span className="font-medium">{config.name}</span>
              {definitions.filter((field) => !field.settingKey && valueFor(config, field) !== undefined).map((field) => (
                <div key={field.code} className="text-xs text-muted-foreground">
                  {field.name} · {valueFor(config, field) ? 'Yes' : 'No'}
                </div>
              ))}
            </td>
            <td className="px-4 py-3">{config.allowVendorBidding ? 'Vendors set rates' : 'Fixed rate'}</td>
            <td className="px-4 py-3 text-sm text-muted-foreground">{defaultsSummary(config).join(' · ') || 'System defaults'}</td>
            <td className="px-4 py-3"><StatusBadge active={config.isActive} /></td>
            {canManage && (
              <td className="px-4 py-3">
                <Button type="button" size="sm" variant="outline" aria-label={`Edit ${config.name}`}
                  disabled={save.isPending || settingPending} onClick={() => start(config)}><Pencil /> Edit</Button>
              </td>
            )}
          </tr>
        ))}
      </Table>
      )}</Paged>
    )}
  </>
}

const num = (v: string) => (v.trim() === '' ? null : Number(v))

/** Short list of what a config changes on new requests, for the table. */
function defaultsSummary(c: RequestDefaults & { allowVendorBidding: boolean }) {
  const out: string[] = []
  if (c.approvalMode) out.push(APPROVAL_LABEL[c.approvalMode])
  if (c.allowVendorBidding && c.maxBidResponses) out.push(`up to ${c.maxBidResponses} accepts`)
  if (c.requestExpiryMin) out.push(`open ${c.requestExpiryMin} min`)
  if (c.bidExpiryMin) out.push(`each offer ${c.bidExpiryMin} min`)
  if (c.vehicleDetailsRequired === false) out.push('confirmed at approval')
  else if (c.vehicleDetailsDueHours) out.push(`vehicle details within ${c.vehicleDetailsDueHours} h`)
  return out
}

function RequestDefaultsFields({ draft, system, onChange }: {
  draft: BookingTypeInput; system?: BidConfig; onChange: (d: RequestDefaults) => void
}) {
  const sys = (v?: number) => (v ? `System default: ${v}` : 'Empty uses the system default')
  const details = draft.vehicleDetailsRequired == null ? '' : String(draft.vehicleDetailsRequired)
  return (
    <fieldset className="grid gap-3 rounded-md border p-3">
      <legend className="px-1 text-sm font-medium">New requests with this config</legend>
      <p className="text-sm text-muted-foreground">These fill the new request form. Leave a field empty to use the system default.</p>
      <div className="grid gap-3 sm:grid-cols-2">
        <Field id="bt-approval" label="Approval">
          <select className={selectClass} value={draft.approvalMode ?? ''}
            onChange={(e) => onChange({ approvalMode: (e.target.value || null) as ApprovalMode | null })}>
            <option value="">System default (manual)</option>
            {(Object.keys(APPROVAL_LABEL) as ApprovalMode[])
              .filter((m) => draft.allowVendorBidding || m !== 'AUTO_LOWEST_RATE')
              .map((m) => <option key={m} value={m}>{APPROVAL_LABEL[m]}</option>)}
          </select>
        </Field>
        {draft.allowVendorBidding ? (
          <Field id="bt-max" label="Most vendors who can accept" hint={sys(system?.maxBidResponses)}>
            <Input type="number" min="1" max="20" inputMode="numeric" value={draft.maxBidResponses ?? ''}
              onChange={(e) => onChange({ maxBidResponses: num(e.target.value) })} />
          </Field>
        ) : <p className="self-end pb-2 text-sm text-muted-foreground">Fixed rate: the first vendor who accepts gets it.</p>}
        <Field id="bt-request-min" label="Request open for (minutes)" hint={sys(system?.requestExpiryMin)}>
          <Input type="number" min="1" max="10080" inputMode="numeric" value={draft.requestExpiryMin ?? ''}
            onChange={(e) => onChange({ requestExpiryMin: num(e.target.value) })} />
        </Field>
        <Field id="bt-offer-min" label="Each offer open for (minutes)" hint={sys(system?.bidExpiryMin)}>
          <Input type="number" min="1" max="10080" inputMode="numeric" value={draft.bidExpiryMin ?? ''}
            onChange={(e) => onChange({ bidExpiryMin: num(e.target.value) })} />
        </Field>
        <Field id="bt-details" label="Vehicle details after approval">
          <select className={selectClass} value={details}
            onChange={(e) => onChange({ vehicleDetailsRequired: e.target.value === '' ? null : e.target.value === 'true' })}>
            <option value="">System default (required)</option>
            <option value="true">Required</option>
            <option value="false">Not needed: confirm at approval</option>
          </select>
        </Field>
        {draft.vehicleDetailsRequired !== false && (
          <Field id="bt-due" label="Vehicle details due within (hours)" hint={sys(system?.vehicleInfoHours)}>
            <Input type="number" min="1" max="168" inputMode="numeric" value={draft.vehicleDetailsDueHours ?? ''}
              onChange={(e) => onChange({ vehicleDetailsDueHours: num(e.target.value) })} />
          </Field>
        )}
      </div>
    </fieldset>
  )
}
