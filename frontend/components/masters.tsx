'use client'

import { useEffect, useRef } from 'react'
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
  const nav = useRef<HTMLElement>(null)
  // Keep the current tab in view when the row scrolls (phones).
  useEffect(() => {
    nav.current?.querySelector('[aria-current=page]')?.scrollIntoView({ block: 'nearest', inline: 'nearest' })
  }, [pathname])
  return (
    // One row of tabs; on narrow screens it scrolls sideways instead of wrapping. The bottom line is an inset
    // shadow, not a border, so the active tab's underline is not clipped by the scroll box.
    <nav ref={nav} aria-label="Masters" className="mb-6 flex gap-x-1 overflow-x-auto shadow-[inset_0_-1px_0_var(--border)] [scrollbar-width:none] [&::-webkit-scrollbar]:hidden">
      {mastersFor(role).map(({ href, label, icon: Icon }) => {
        const active = pathname === href || pathname.startsWith(`${href}/`)
        return (
          <Link
            key={href}
            href={href}
            aria-current={active ? 'page' : undefined}
            className={cn(
              'flex shrink-0 items-center gap-2 whitespace-nowrap border-b-2 border-transparent px-3 py-2.5 text-sm text-muted-foreground hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring',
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
