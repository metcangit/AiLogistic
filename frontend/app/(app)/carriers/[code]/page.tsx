'use client'

import Link from 'next/link'
import { useParams } from 'next/navigation'
import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { get } from '@/lib/api'
import { useAuth } from '@/lib/auth'
import { can } from '@/lib/permissions'
import type { UserPage } from '@/lib/types'
import { useAddVehicle, useCarrier, useCarriers, useLinkVendor } from '@/hooks/use-fleet'
import { useVehicleTypes } from '@/hooks/use-bookings'
import { useBranches } from '@/hooks/use-locations'
import { DetailList } from '@/components/detail'
import { PageHeader } from '@/components/app-shell'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Card, CardContent } from '@/components/ui/card'
import { StatusBadge } from '@/components/ui/badge'
import { LoadingRows, QueryError } from '@/components/query-state'
import { Note, problem, selectClass } from '@/components/bookings/parts'

const emptyVehicle = { registrationNumber: '', vehicleType: '', length: '', breadth: '', capacity: '', trailers: '' }

/** Only the filled-in optional fields are sent. */
function vehicleInput(v: typeof emptyVehicle) {
  const trailerNumbers = v.trailers.split(',').map((t) => t.trim()).filter(Boolean)
  return {
    registrationNumber: v.registrationNumber,
    vehicleType: v.vehicleType,
    ...(v.length ? { length: Number(v.length) } : {}),
    ...(v.breadth ? { breadth: Number(v.breadth) } : {}),
    ...(v.capacity ? { capacity: Number(v.capacity) } : {}),
    ...(trailerNumbers.length ? { trailerNumbers } : {}),
  }
}

export default function CarrierPage() {
  const { code } = useParams<{ code: string }>()
  const { user } = useAuth()
  const carrier = useCarrier(code)
  const types = useVehicleTypes()
  const manage = can(user?.role, 'carriers:update')
  const canAddVehicle = can(user?.role, 'vehicles:create')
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

  if (carrier.isPending) return <LoadingRows rows={4} />
  if (carrier.isError) return <><PageHeader title="Carrier" back={{ href: '/carriers', label: 'Carriers' }} /><QueryError error={carrier.error} what="view this carrier" /></>
  const c = carrier.data
  const typeName = (t?: string | null) => types.data?.find((x) => x.code === t)?.name ?? t
  // A vendor belongs to exactly one carrier, so linking one that is with another carrier moves it here.
  const vendorAccounts = (vendors.data?.users ?? []).filter((u) => u.role === 'vendor' && u.is_active && u.carrierCode !== c.code)
  const carrierName = (code?: string | null) => allCarriers.data?.find((x) => x.code === code)?.name ?? code

  return (
    <>
      <PageHeader title={<span className="flex items-center gap-3">{c.name} <StatusBadge active={c.isActive} /></span>} description={[c.contactName, c.contactPhone].filter(Boolean).join(' · ') || undefined} back={{ href: '/carriers', label: 'Carriers' }} />
      {msg && <Note tone={msg.tone}>{msg.text}</Note>}
      <Card className="mb-6"><CardContent>
        <DetailList items={[
          ['Email', c.contactEmail || '—'],
          ['Backup email', c.backupEmail || '—'],
          ['Vehicle types', c.vehicleTypeCodes.map(typeName).join(', ') || '—'],
          ['Branches', c.branchCodes.map((b) => branches.data?.find((x) => x.code === b)?.name ?? b).join(', ') || '—'],
        ]} />
      </CardContent></Card>
      <div className="grid gap-6 lg:grid-cols-3">
        <Card><CardContent className="grid gap-3">
          <h2 className="text-sm font-semibold">Vehicles</h2>
          <ul className="grid gap-2 text-sm">
            {c.vehicles.length === 0 && <li className="text-muted-foreground">No vehicles. Without one, this carrier gets no bids.</li>}
            {c.vehicles.map((v) => <li key={v.code} className="flex items-center justify-between gap-2"><span><span className="font-mono">{v.registrationNumber}</span><span className="block text-xs text-muted-foreground">{typeName(v.vehicleType)}{v.length != null && v.breadth != null && ` · ${v.length} × ${v.breadth} m`}{v.capacity != null && ` · ${v.capacity} t`}</span>{!!v.trailerNumbers?.length && <span className="block text-xs text-muted-foreground">Trailers {v.trailerNumbers.join(', ')}</span>}</span><StatusBadge active={v.isActive} /></li>)}
          </ul>
          {canAddVehicle && (
            <div className="grid gap-2 border-t pt-3">
              <Input placeholder="Registration, e.g. MH 04 KL 2210" aria-label="Registration number" value={veh.registrationNumber} onChange={(e) => setVeh({ ...veh, registrationNumber: e.target.value })} />
              <select className={selectClass} aria-label="Vehicle type" value={veh.vehicleType} onChange={(e) => setVeh({ ...veh, vehicleType: e.target.value })}>
                <option value="">Choose a type</option>{types.data?.map((t) => <option key={t.code} value={t.code}>{t.name}</option>)}
              </select>
              <div className="grid grid-cols-3 gap-2">
                <Input type="number" min="0" step="any" placeholder="L (m)" aria-label="Length in metres" value={veh.length} onChange={(e) => setVeh({ ...veh, length: e.target.value })} />
                <Input type="number" min="0" step="any" placeholder="B (m)" aria-label="Breadth in metres" value={veh.breadth} onChange={(e) => setVeh({ ...veh, breadth: e.target.value })} />
                <Input type="number" min="0" step="any" placeholder="Tons" aria-label="Capacity in tonnes" value={veh.capacity} onChange={(e) => setVeh({ ...veh, capacity: e.target.value })} />
              </div>
              <Input placeholder="Trailer numbers, comma separated" aria-label="Trailer numbers" value={veh.trailers} onChange={(e) => setVeh({ ...veh, trailers: e.target.value })} />
              <Button variant="outline" disabled={!veh.registrationNumber.trim() || !veh.vehicleType || addVehicle.isPending}
                onClick={() => addVehicle.mutate(vehicleInput(veh), { onSuccess: () => { setVeh(emptyVehicle); ok('Vehicle added.') }, onError: fail })}>Add vehicle</Button>
            </div>
          )}
        </CardContent></Card>
        <Card><CardContent className="grid gap-3">
          <h2 className="text-sm font-semibold">Field executives</h2>
          <p className="text-xs text-muted-foreground">Drivers of this carrier. They are users with the type Field executive.</p>
          <ul className="grid gap-2 text-sm">
            {c.fieldExecutives.length === 0 && <li className="text-muted-foreground">No field executives yet.</li>}
            {c.fieldExecutives.map((d) => <li key={d.code} className="flex items-center justify-between gap-2"><Link href={`/users/${d.code}`} className="hover:text-primary hover:underline">{d.name}{d.phone && <span className="block text-xs text-muted-foreground">{d.phone}</span>}</Link><StatusBadge active={d.isActive} /></li>)}
          </ul>
          {can(user?.role, 'users:create') && (
            <Button asChild variant="outline"><Link href="/users/new">Add field executive</Link></Button>
          )}
        </CardContent></Card>
        <Card><CardContent className="grid gap-3">
          <h2 className="text-sm font-semibold">Vendor accounts</h2>
          <p className="text-xs text-muted-foreground">People who sign in to answer this carrier’s bids. Create them on the Users page with the Vendor role and this carrier.</p>
          <ul className="grid gap-2 text-sm">
            {c.users.length === 0 && <li className="text-muted-foreground">No vendor account linked yet.</li>}
            {c.users.map((u) => (
              <li key={u.code} className="flex items-center justify-between gap-2">
                <span>{u.fullName}<span className="block text-xs text-muted-foreground">@{u.username}</span></span>
              </li>
            ))}
          </ul>
          {manage && (
            <div className="grid gap-2 border-t pt-3">
              <select className={selectClass} aria-label="Vendor account to link" value={vendor} onChange={(e) => setVendor(e.target.value)}>
                <option value="">Choose a vendor account</option>
                {vendorAccounts.map((u) => <option key={u.code} value={u.code}>{u.full_name} (@{u.username}){u.carrierCode ? ` · now with ${carrierName(u.carrierCode)}` : ''}</option>)}
              </select>
              <Button variant="outline" disabled={!vendor || link.isPending} onClick={() => link.mutate(vendor, { onSuccess: () => { setVendor(''); ok('Vendor account moved to this carrier.') }, onError: fail })}>Move account here</Button>
            </div>
          )}
        </CardContent></Card>
      </div>
    </>
  )
}
