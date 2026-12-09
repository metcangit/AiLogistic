'use client'

import { useParams } from 'next/navigation'
import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { get } from '@/lib/api'
import { useAuth } from '@/lib/auth'
import { can } from '@/lib/permissions'
import type { UserPage } from '@/lib/types'
import { useAddDriver, useAddVehicle, useCarrier, useLinkVendor, useUnlinkVendor } from '@/hooks/use-fleet'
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
  const manage = can(user?.role, 'fleet:manage')
  const vendors = useQuery({ queryKey: ['users', 'vendors'], enabled: manage && can(user?.role, 'users:read'), queryFn: () => get<UserPage>('/users?limit=100') })
  const addVehicle = useAddVehicle(code)
  const addDriver = useAddDriver(code)
  const link = useLinkVendor(code)
  const unlink = useUnlinkVendor(code)
  const [veh, setVeh] = useState({ registrationNumber: '', vehicleType: '' })
  const [driver, setDriver] = useState({ name: '', phone: '' })
  const [vendor, setVendor] = useState('')
  const [msg, setMsg] = useState<{ tone: 'good' | 'error'; text: string } | null>(null)
  const ok = (text: string) => setMsg({ tone: 'good', text })
  const fail = (e: unknown) => setMsg({ tone: 'error', text: problem(e) })

  if (carrier.isPending) return <LoadingRows rows={4} />
  if (carrier.isError) return <><PageHeader title="Carrier" back={{ href: '/carriers', label: 'Carriers' }} /><QueryError error={carrier.error} what="view this carrier" /></>
  const c = carrier.data
  const typeName = (t?: string | null) => types.data?.find((x) => x.code === t)?.name ?? t
  const vendorAccounts = (vendors.data?.users ?? []).filter((u) => u.role === 'vendor' && u.is_active && !c.users.some((x) => x.userCode === u.code))

  return (
    <>
      <PageHeader title={<span className="flex items-center gap-3">{c.name} <StatusBadge active={c.isActive} /></span>} description={[c.contactName, c.contactPhone].filter(Boolean).join(' · ') || undefined} back={{ href: '/carriers', label: 'Carriers' }} />
      {msg && <Note tone={msg.tone}>{msg.text}</Note>}
      <div className="grid gap-6 lg:grid-cols-3">
        <Card><CardContent className="grid gap-3">
          <h2 className="text-sm font-semibold">Vehicles</h2>
          <ul className="grid gap-2 text-sm">
            {c.vehicles.length === 0 && <li className="text-muted-foreground">No vehicles. Without one, this carrier gets no bids.</li>}
            {c.vehicles.map((v) => <li key={v.code} className="flex items-center justify-between gap-2"><span><span className="font-mono">{v.registrationNumber}</span><span className="block text-xs text-muted-foreground">{typeName(v.vehicleType)}</span></span><StatusBadge active={v.isActive} /></li>)}
          </ul>
          {manage && (
            <div className="grid gap-2 border-t pt-3">
              <Input placeholder="Registration, e.g. MH 04 KL 2210" aria-label="Registration number" value={veh.registrationNumber} onChange={(e) => setVeh({ ...veh, registrationNumber: e.target.value })} />
              <select className={selectClass} aria-label="Vehicle type" value={veh.vehicleType} onChange={(e) => setVeh({ ...veh, vehicleType: e.target.value })}>
                <option value="">Choose a type</option>{types.data?.map((t) => <option key={t.code} value={t.code}>{t.name}</option>)}
              </select>
              <Button variant="outline" disabled={!veh.registrationNumber.trim() || !veh.vehicleType || addVehicle.isPending}
                onClick={() => addVehicle.mutate(veh, { onSuccess: () => { setVeh({ registrationNumber: '', vehicleType: '' }); ok('Vehicle added.') }, onError: fail })}>Add vehicle</Button>
            </div>
          )}
        </CardContent></Card>
        <Card><CardContent className="grid gap-3">
          <h2 className="text-sm font-semibold">Drivers</h2>
          <ul className="grid gap-2 text-sm">
            {c.drivers.length === 0 && <li className="text-muted-foreground">No drivers yet.</li>}
            {c.drivers.map((d) => <li key={d.code} className="flex items-center justify-between gap-2"><span>{d.name}{d.phone && <span className="block text-xs text-muted-foreground">{d.phone}</span>}</span><StatusBadge active={d.isActive} /></li>)}
          </ul>
          {manage && (
            <div className="grid gap-2 border-t pt-3">
              <Input placeholder="Driver name" aria-label="Driver name" value={driver.name} onChange={(e) => setDriver({ ...driver, name: e.target.value })} />
              <Input placeholder="Phone (optional)" aria-label="Driver phone" value={driver.phone} onChange={(e) => setDriver({ ...driver, phone: e.target.value })} />
              <Button variant="outline" disabled={!driver.name.trim() || addDriver.isPending}
                onClick={() => addDriver.mutate({ name: driver.name, ...(driver.phone ? { phone: driver.phone } : {}) }, { onSuccess: () => { setDriver({ name: '', phone: '' }); ok('Driver added.') }, onError: fail })}>Add driver</Button>
            </div>
          )}
        </CardContent></Card>
        <Card><CardContent className="grid gap-3">
          <h2 className="text-sm font-semibold">Vendor accounts</h2>
          <p className="text-xs text-muted-foreground">People who sign in to answer this carrier’s bids. Create them on the Users page with the Vendor role.</p>
          <ul className="grid gap-2 text-sm">
            {c.users.length === 0 && <li className="text-muted-foreground">No vendor account linked yet.</li>}
            {c.users.map((u) => (
              <li key={u.code} className="flex items-center justify-between gap-2">
                <span>{u.fullName}<span className="block text-xs text-muted-foreground">@{u.username}</span></span>
                {manage && <Button size="sm" variant="ghost" className="text-destructive" disabled={unlink.isPending} onClick={() => unlink.mutate(u.userCode, { onSuccess: () => ok('Account unlinked.'), onError: fail })}>Unlink</Button>}
              </li>
            ))}
          </ul>
          {manage && (
            <div className="grid gap-2 border-t pt-3">
              <select className={selectClass} aria-label="Vendor account to link" value={vendor} onChange={(e) => setVendor(e.target.value)}>
                <option value="">Choose a vendor account</option>
                {vendorAccounts.map((u) => <option key={u.code} value={u.code}>{u.full_name} (@{u.username})</option>)}
              </select>
              <Button variant="outline" disabled={!vendor || link.isPending} onClick={() => link.mutate(vendor, { onSuccess: () => { setVendor(''); ok('Vendor account linked.') }, onError: fail })}>Link account</Button>
            </div>
          )}
        </CardContent></Card>
      </div>
    </>
  )
}
