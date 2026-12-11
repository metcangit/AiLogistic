'use client'

import { Paged } from '@/components/list-toolbar'
import Link from 'next/link'
import { useParams } from 'next/navigation'
import { useEditParam } from '@/lib/use-edit-param'
import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { get } from '@/lib/api'
import { useAuth } from '@/lib/auth'
import { can } from '@/lib/permissions'
import type { UserPage } from '@/lib/types'
import { useAddVehicle, useCarrier, useCarriers, useLinkVendor, useUpdateCarrier, useUpdateVehicle, type CarrierDetail } from '@/hooks/use-fleet'
import { useVehicleTypes } from '@/hooks/use-bookings'
import { useBranches } from '@/hooks/use-locations'
import { DetailList } from '@/components/detail'
import { PageHeader } from '@/components/app-shell'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Card, CardContent } from '@/components/ui/card'
import { StatusBadge } from '@/components/ui/badge'
import { choosableTypes, emptyVehicle, vehicleForm, vehicleInput, vehiclePatch } from '@/lib/vehicle'
import { CheckList } from '@/components/check-list'
import { LoadingRows, QueryError } from '@/components/query-state'
import { Note, problem, selectClass } from '@/components/bookings/parts'

export default function CarrierPage() {
  const { code } = useParams<{ code: string }>()
  const { user } = useAuth()
  const carrier = useCarrier(code)
  const types = useVehicleTypes()
  const manage = can(user?.role, 'carriers:update')
  const canAddVehicle = can(user?.role, 'vehicles:create')
  const canEditVehicle = can(user?.role, 'vehicles:update')
  const updateCarrier = useUpdateCarrier(code)
  const updateVehicle = useUpdateVehicle()
  const [editing, setEditing] = useState<ReturnType<typeof carrierForm> | null>(null)
  const [editVeh, setEditVeh] = useState<{ code: string; form: typeof emptyVehicle } | null>(null)
  const vendors = useQuery({ queryKey: ['users', 'vendors'], enabled: manage && can(user?.role, 'users:read'), queryFn: () => get<UserPage>('/users?limit=100') })
  const addVehicle = useAddVehicle(code)
  const link = useLinkVendor(code)
  const allCarriers = useCarriers()
  const [veh, setVeh] = useState(emptyVehicle)
  const branches = useBranches()
  const [vendor, setVendor] = useState('')
  const [msg, setMsg] = useState<{ tone: 'good' | 'error'; text: string } | null>(null)
  const ok = (text: string) => setMsg({ tone: 'good', text })
  const fail = (e: unknown) => setMsg({ tone: 'error', text: problem(e) })
  useEditParam(manage && !!carrier.data, () => carrier.data && setEditing(carrierForm(carrier.data)))

  if (carrier.isPending) return <LoadingRows rows={4} />
  if (carrier.isError) return <><PageHeader title="Carrier" back={{ href: '/carriers', label: 'Carriers' }} /><QueryError error={carrier.error} what="view this carrier" /></>
  const c = carrier.data
  const typeName = (t?: string | null) => types.data?.find((x) => x.code === t)?.name ?? t
  // A vendor belongs to exactly one carrier, so linking one that is with another carrier moves it here.
  const vendorAccounts = (vendors.data?.users ?? []).filter((u) => u.role === 'vendor' && u.isActive && u.carrierCode !== c.code)
  const carrierName = (code?: string | null) => allCarriers.data?.find((x) => x.code === code)?.name ?? code

  return (
    <>
      <PageHeader title={<span className="flex items-center gap-3">{c.name} <StatusBadge active={c.isActive} /></span>} description={[c.contactName, c.contactPhone].filter(Boolean).join(' · ') || undefined} back={{ href: '/carriers', label: 'Carriers' }} />
      {msg && <Note tone={msg.tone}>{msg.text}</Note>}
      <Card className="mb-6"><CardContent className="grid gap-4">
        {!editing ? (
          <>
            <DetailList items={[
              ['Email', c.contactEmail || '—'],
              ['Backup email', c.backupEmail || '—'],
              ['Vehicle types', c.vehicleTypeCodes.map(typeName).join(', ') || 'All (no limit)'],
              ['Branches', c.branchCodes.map((b) => branches.data?.find((x) => x.code === b)?.name ?? b).join(', ') || 'All (no limit)'],
            ]} />
            {manage && (
              <div className="flex flex-wrap gap-2 border-t pt-3">
                <Button variant="outline" onClick={() => { setMsg(null); setEditing(carrierForm(c)) }}>Edit carrier</Button>
                <Button variant="ghost" disabled={updateCarrier.isPending}
                  onClick={() => updateCarrier.mutate({ isActive: !c.isActive }, { onSuccess: (x) => ok(x.isActive ? `${x.name} switched on. It gets offers again.` : `${x.name} switched off. It gets no new offers.`), onError: fail })}>
                  {c.isActive ? 'Switch carrier off' : 'Switch carrier on'}
                </Button>
              </div>
            )}
          </>
        ) : (
          <div className="grid gap-3">
            <h2 className="text-sm font-semibold">Edit carrier</h2>
            <div className="grid gap-3 sm:grid-cols-2">
              <Input aria-label="Carrier name" placeholder="Carrier name" value={editing.name} onChange={(e) => setEditing({ ...editing, name: e.target.value })} />
              <Input aria-label="Contact name" placeholder="Contact name" value={editing.contactName} onChange={(e) => setEditing({ ...editing, contactName: e.target.value })} />
              <Input type="tel" aria-label="Contact phone" placeholder="Contact phone" value={editing.contactPhone} onChange={(e) => setEditing({ ...editing, contactPhone: e.target.value })} />
              <Input type="email" aria-label="Email" placeholder="Email" value={editing.contactEmail} onChange={(e) => setEditing({ ...editing, contactEmail: e.target.value })} />
              <Input type="email" aria-label="Backup email" placeholder="Backup email" value={editing.backupEmail} onChange={(e) => setEditing({ ...editing, backupEmail: e.target.value })} />
            </div>
            <div className="grid gap-3 sm:grid-cols-2">
              <CheckList label="Vehicle types" options={choosableTypes(types.data, editing.vehicleTypeCodes)} value={editing.vehicleTypeCodes} onChange={(vehicleTypeCodes) => setEditing({ ...editing, vehicleTypeCodes })} />
              <CheckList label="Branches" options={branches.data ?? []} value={editing.branchCodes} onChange={(branchCodes) => setEditing({ ...editing, branchCodes })} />
            </div>
            <p className="text-xs text-muted-foreground">The carrier only gets offers for the vehicle types it lists and for requests picked up at the branches it lists. Leave a list empty for no limit.</p>
            <div className="flex flex-wrap gap-2">
              <Button disabled={!editing.name.trim() || updateCarrier.isPending}
                onClick={() => updateCarrier.mutate({ ...editing, contactName: editing.contactName || null, contactPhone: editing.contactPhone || null, contactEmail: editing.contactEmail || null, backupEmail: editing.backupEmail || null },
                  { onSuccess: () => { setEditing(null); ok('Carrier saved.') }, onError: fail })}>Save carrier</Button>
              <Button variant="ghost" onClick={() => setEditing(null)}>Cancel</Button>
            </div>
          </div>
        )}
      </CardContent></Card>
      {/* Three cards side by side only from 1280px; next to the sidebar at 1024px each would be ~230px wide. */}
      <div className="grid gap-6 md:grid-cols-2 xl:grid-cols-3">
        <Card><CardContent className="grid gap-3">
          <h2 className="text-sm font-semibold">Vehicles</h2>
          <Paged rows={c.vehicles} size={10} hideSingle noun="vehicles">{(pageVehicles) => (
          <ul className="grid gap-2 text-sm">
            {c.vehicles.length === 0 && <li className="text-muted-foreground">No vehicles. Without one, this carrier gets no offers.</li>}
            {pageVehicles.map((v) => editVeh?.code === v.code ? (
              <li key={v.code} className="grid gap-2 rounded-md border p-2">
                <VehicleFields value={editVeh.form} onChange={(form) => setEditVeh({ code: v.code, form })} types={choosableTypes(types.data, [v.vehicleTypeCode])} />
                <div className="flex flex-wrap gap-2">
                  <Button size="sm" disabled={!editVeh.form.registrationNumber.trim() || !editVeh.form.vehicleTypeCode || updateVehicle.isPending}
                    onClick={() => updateVehicle.mutate({ code: v.code, ...vehiclePatch(editVeh.form) }, { onSuccess: () => { setEditVeh(null); ok('Vehicle saved.') }, onError: fail })}>Save vehicle</Button>
                  <Button size="sm" variant="ghost" onClick={() => setEditVeh(null)}>Cancel</Button>
                </div>
              </li>
            ) : (
              <li key={v.code} className="flex items-start justify-between gap-2">
                <span><span className="whitespace-nowrap font-mono">{v.registrationNumber}</span><span className="block text-xs text-muted-foreground">{typeName(v.vehicleTypeCode)}{v.length != null && v.breadth != null && ` · ${v.length} × ${v.breadth} m`}{v.capacity != null && ` · ${v.capacity} t`}</span>{!!v.trailerNumbers?.length && <span className="block text-xs text-muted-foreground">Trailers {v.trailerNumbers.join(', ')}</span>}</span>
                <span className="flex flex-col items-end gap-1">
                  <StatusBadge active={v.isActive} />
                  {canEditVehicle && (
                    <span className="flex gap-1">
                      <Button size="sm" variant="ghost" aria-label={`Edit ${v.registrationNumber}`} onClick={() => { setMsg(null); setEditVeh({ code: v.code, form: vehicleForm(v) }) }}>Edit</Button>
                      <Button size="sm" variant="ghost" aria-label={`${v.isActive ? 'Switch off' : 'Switch on'} ${v.registrationNumber}`} disabled={updateVehicle.isPending}
                        onClick={() => updateVehicle.mutate({ code: v.code, isActive: !v.isActive }, { onSuccess: () => ok(v.isActive ? `${v.registrationNumber} switched off. It is not offered for new bookings.` : `${v.registrationNumber} switched on.`), onError: fail })}>
                        {v.isActive ? 'Switch off' : 'Switch on'}
                      </Button>
                    </span>
                  )}
                </span>
              </li>
            ))}
          </ul>
          )}</Paged>
          {canAddVehicle && (
            <div className="grid gap-2 border-t pt-3">
              <VehicleFields value={veh} onChange={setVeh} types={choosableTypes(types.data)} />
              <Button variant="outline" disabled={!veh.registrationNumber.trim() || !veh.vehicleTypeCode || addVehicle.isPending}
                onClick={() => addVehicle.mutate(vehicleInput(veh), { onSuccess: () => { setVeh(emptyVehicle); ok('Vehicle added.') }, onError: fail })}>Add vehicle</Button>
            </div>
          )}
        </CardContent></Card>
        <Card><CardContent className="grid gap-3">
          <h2 className="text-sm font-semibold">Field executives</h2>
          <p className="text-xs text-muted-foreground">Drivers of this carrier. They are users with the type Field executive.</p>
          <Paged rows={c.fieldExecutives} size={10} hideSingle noun="field executives">{(pageDrivers) => (
          <ul className="grid gap-2 text-sm">
            {c.fieldExecutives.length === 0 && <li className="text-muted-foreground">No field executives yet.</li>}
            {pageDrivers.map((d) => <li key={d.code} className="flex items-center justify-between gap-2"><Link href={`/users/${d.code}`} className="hover:text-primary hover:underline">{d.name}{d.phone && <span className="block text-xs text-muted-foreground">{d.phone}</span>}</Link><StatusBadge active={d.isActive} /></li>)}
          </ul>
          )}</Paged>
          {can(user?.role, 'users:create') && (
            <Button asChild variant="outline"><Link href={`/users/new?role=driver&carrier=${c.code}`}>Add field executive</Link></Button>
          )}
        </CardContent></Card>
        <Card><CardContent className="grid gap-3">
          <h2 className="text-sm font-semibold">Vendor accounts</h2>
          <p className="text-xs text-muted-foreground">People who sign in to answer this carrier’s offers. Create them on the Users page with the Vendor role and this carrier.</p>
          <Paged rows={c.users} size={10} hideSingle noun="accounts">{(pageUsers) => (
          <ul className="grid gap-2 text-sm">
            {c.users.length === 0 && <li className="text-muted-foreground">No vendor account linked yet.</li>}
            {pageUsers.map((u) => (
              <li key={u.code} className="flex items-center justify-between gap-2">
                <span>{u.fullName}<span className="block text-xs text-muted-foreground">@{u.username}</span></span>
              </li>
            ))}
          </ul>
          )}</Paged>
          {manage && (
            <div className="grid gap-2 border-t pt-3">
              <select className={selectClass} aria-label="Vendor account to link" value={vendor} onChange={(e) => setVendor(e.target.value)}>
                <option value="">Choose a vendor account</option>
                {vendorAccounts.map((u) => <option key={u.code} value={u.code}>{u.fullName} (@{u.username}){u.carrierCode ? ` · now with ${carrierName(u.carrierCode)}` : ''}</option>)}
              </select>
              <Button variant="outline" disabled={!vendor || link.isPending} onClick={() => link.mutate(vendor, { onSuccess: () => { setVendor(''); ok('Vendor account moved to this carrier.') }, onError: fail })}>Move account here</Button>
            </div>
          )}
        </CardContent></Card>
      </div>
    </>
  )
}

function carrierForm(c: CarrierDetail) {
  return { name: c.name ?? '', contactName: c.contactName ?? '', contactPhone: c.contactPhone ?? '', contactEmail: c.contactEmail ?? '', backupEmail: c.backupEmail ?? '', vehicleTypeCodes: c.vehicleTypeCodes, branchCodes: c.branchCodes }
}

/** Registration, type, size, capacity and trailers; used to add a vehicle and to edit one. */
function VehicleFields({ value: v, onChange, types }: { value: typeof emptyVehicle; onChange: (v: typeof emptyVehicle) => void; types: { code: string; name?: string | null }[] }) {
  return (
    <>
      <Input placeholder="Registration, e.g. MH 04 KL 2210" aria-label="Registration number" value={v.registrationNumber} onChange={(e) => onChange({ ...v, registrationNumber: e.target.value })} />
      <select className={selectClass} aria-label="Vehicle type" value={v.vehicleTypeCode} onChange={(e) => onChange({ ...v, vehicleTypeCode: e.target.value })}>
        <option value="">Choose a type</option>{types.map((t) => <option key={t.code} value={t.code}>{t.name}</option>)}
      </select>
      <div className="grid grid-cols-3 gap-2">
        <Input type="number" min="0" step="any" placeholder="L (m)" aria-label="Length in metres" value={v.length} onChange={(e) => onChange({ ...v, length: e.target.value })} />
        <Input type="number" min="0" step="any" placeholder="B (m)" aria-label="Breadth in metres" value={v.breadth} onChange={(e) => onChange({ ...v, breadth: e.target.value })} />
        <Input type="number" min="0" step="any" placeholder="Tons" aria-label="Capacity in tonnes" value={v.capacity} onChange={(e) => onChange({ ...v, capacity: e.target.value })} />
      </div>
      <Input placeholder="Trailer numbers, comma separated" aria-label="Trailer numbers" value={v.trailers} onChange={(e) => onChange({ ...v, trailers: e.target.value })} />
    </>
  )
}
