'use client'

import Link from 'next/link'
import { usePathname } from 'next/navigation'
import { Building2, ListOrdered, Map, Shapes, Truck, Users, Warehouse } from 'lucide-react'
import { can } from '@/lib/permissions'
import type { Role } from '@/lib/types'
import { cn } from '@/lib/utils'

/** The master-data screens, in tab order. */
export const MASTERS = [
  { href: '/masters/vehicles', label: 'Vehicles', icon: Truck, permission: 'carriers:read' },
  { href: '/masters/vehicle-types', label: 'Vehicle types', icon: Shapes, permission: 'vehicle_types:read' },
  { href: '/carriers', label: 'Carriers', icon: Warehouse, permission: 'carriers:read' },
  { href: '/users', label: 'Users', icon: Users, permission: 'users:read' },
  { href: '/branches', label: 'Branches', icon: Building2, permission: 'locations:read' },
  { href: '/cities', label: 'Cities', icon: Map, permission: 'locations:read' },
  { href: '/bid-priorities', label: 'Bid priorities', icon: ListOrdered, permission: 'bid_priorities:read' },
]

export const mastersFor = (role: Role | undefined) => MASTERS.filter((m) => can(role, m.permission))

export const isMasterPath = (pathname: string) =>
  pathname === '/masters' || MASTERS.some((m) => pathname === m.href || pathname.startsWith(`${m.href}/`))

export function MasterTabs({ role }: { role: Role | undefined }) {
  const pathname = usePathname()
  return (
    <nav aria-label="Masters" className="mb-6 flex flex-wrap gap-x-1 border-b">
      {mastersFor(role).map(({ href, label, icon: Icon }) => {
        const active = pathname === href || pathname.startsWith(`${href}/`)
        return (
          <Link
            key={href}
            href={href}
            aria-current={active ? 'page' : undefined}
            className={cn(
              '-mb-px flex shrink-0 items-center gap-2 border-b-2 border-transparent px-3 py-2.5 text-sm text-muted-foreground hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring',
              active && 'border-primary font-medium text-foreground',
            )}
          >
            <Icon className="size-4" />
            {label}
          </Link>
        )
      })}
    </nav>
  )
}
