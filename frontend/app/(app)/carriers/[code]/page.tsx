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
import { PageHeader } from '@/components/app-shell'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Card, CardContent } from '@/components/ui/card'
import { StatusBadge } from '@/components/ui/badge'
import { LoadingRows, QueryError } from '@/components/query-state'
import { Note, problem, selectClass } from '@/components/bookings/parts'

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
  const [veh, setVeh] = useState({ registrationNumber: '', vehicleTypeCode: '' })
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
      <div className="grid gap-6 lg:grid-cols-3">
        <Card><CardContent className="grid gap-3">
          <h2 className="text-sm font-semibold">Vehicles</h2>
          <ul className="grid gap-2 text-sm">
            {c.vehicles.length === 0 && <li className="text-muted-foreground">No vehicles. Without one, this carrier gets no bids.</li>}
            {c.vehicles.map((v) => <li key={v.code} className="flex items-center justify-between gap-2"><span><span className="font-mono">{v.registrationNumber}</span><span className="block text-xs text-muted-foreground">{typeName(v.vehicleTypeCode)}</span></span><StatusBadge active={v.isActive} /></li>)}
          </ul>
          {canAddVehicle && (
            <div className="grid gap-2 border-t pt-3">
              <Input placeholder="Registration, e.g. MH 04 KL 2210" aria-label="Registration number" value={veh.registrationNumber} onChange={(e) => setVeh({ ...veh, registrationNumber: e.target.value })} />
              <select className={selectClass} aria-label="Vehicle type" value={veh.vehicleTypeCode} onChange={(e) => setVeh({ ...veh, vehicleTypeCode: e.target.value })}>
                <option value="">Choose a type</option>{types.data?.map((t) => <option key={t.code} value={t.code}>{t.name}</option>)}
              </select>
              <Button variant="outline" disabled={!veh.registrationNumber.trim() || !veh.vehicleTypeCode || addVehicle.isPending}
                onClick={() => addVehicle.mutate(veh, { onSuccess: () => { setVeh({ registrationNumber: '', vehicleTypeCode: '' }); ok('Vehicle added.') }, onError: fail })}>Add vehicle</Button>
            </div>
          )}
        </CardContent></Card>
        <Card><CardContent className="grid gap-3">
          <h2 className="text-sm font-semibold">Drivers</h2>
          <p className="text-xs text-muted-foreground">Driver accounts of this carrier. Its vendors choose from them when they confirm a booking.</p>
          <ul className="grid gap-2 text-sm">
            {c.drivers.length === 0 && <li className="text-muted-foreground">No drivers yet.</li>}
            {c.drivers.map((d) => (
              <li key={d.code} className="flex items-center justify-between gap-2">
                <span><Link href={`/users/${d.code}`} className="hover:text-primary hover:underline">{d.name}</Link><span className="block text-xs text-muted-foreground">@{d.username}</span></span>
                <StatusBadge active={d.isActive} />
              </li>
            ))}
          </ul>
          {can(user?.role, 'users:create') && (
            <div className="grid gap-2 border-t pt-3">
              {/* Drivers are users with role driver (CLAUDE.md), so they are added on the Users page. */}
              <Button variant="outline" asChild><Link href={`/users/new?role=driver&carrier=${c.code}`}>Add driver account</Link></Button>
            </div>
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
