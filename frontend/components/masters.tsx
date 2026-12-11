'use client'

import { useEffect, useRef } from 'react'
import Link from 'next/link'
import { usePathname } from 'next/navigation'
import { Building2, CircleOff, ListOrdered, Map, Settings2, Shapes, Timer, Truck, Users, Warehouse } from 'lucide-react'
import { can } from '@/lib/permissions'
import type { Role } from '@/lib/types'
import { cn } from '@/lib/utils'

type Tab = { href: string; label: string; icon: typeof Truck; permission: string | string[] }

/** Sidebar sections that hold several screens as a row of tabs, in tab order. The screens keep their own URLs. */
export const SECTIONS: { href: string; label: string; tabs: Tab[] }[] = [
  {
    href: '/masters',
    label: 'Masters',
    tabs: [
      { href: '/masters/vehicles', label: 'Vehicles', icon: Truck, permission: 'carriers:read' },
      { href: '/masters/vehicle-types', label: 'Vehicle types', icon: Shapes, permission: 'vehicle_types:read' },
      { href: '/carriers', label: 'Carriers', icon: Warehouse, permission: 'carriers:read' },
      { href: '/masters/booking-types', label: 'Booking types', icon: Settings2, permission: 'booking_types:read' },
      { href: '/bid-priorities', label: 'Carrier priorities', icon: ListOrdered, permission: 'bid_priorities:read' },
      { href: '/masters/expiry-reasons', label: 'Expiry reasons', icon: CircleOff, permission: 'booking_types:read' },
    ],
  },
  {
    href: '/settings',
    label: 'Settings',
    tabs: [
      { href: '/users', label: 'Users', icon: Users, permission: 'users:read' },
      { href: '/branches', label: 'Branches', icon: Building2, permission: 'locations:read' },
      { href: '/cities', label: 'Cities', icon: Map, permission: 'locations:read' },
      { href: '/settings/bid-allocation', label: 'Offer allocation', icon: ListOrdered, permission: 'bid_priorities:read' },
      { href: '/settings/booking-operations', label: 'Booking operations', icon: Timer, permission: ['bookings:run_jobs', 'bookings:rebroadcast'] },
    ],
  },
]

const inTab = (pathname: string, href: string) => pathname === href || pathname.startsWith(`${href}/`)

/** The tabs of a section that this role can open. */
export const tabsFor = (section: string, role: Role | undefined) =>
  (SECTIONS.find((s) => s.href === section)?.tabs ?? []).filter(({ permission }) =>
    typeof permission === 'string' ? can(role, permission) : permission.some((p) => can(role, p)))

/** The section the page belongs to, if any. */
export const sectionOf = (pathname: string) =>
  SECTIONS.find((s) => pathname === s.href || s.tabs.some((t) => inTab(pathname, t.href)))

export function SectionTabs({ section, role }: { section: { href: string; label: string }; role: Role | undefined }) {
  const pathname = usePathname()
  const nav = useRef<HTMLElement>(null)
  // Keep the current tab in view when the row scrolls (phones).
  useEffect(() => {
    nav.current?.querySelector('[aria-current=page]')?.scrollIntoView({ block: 'nearest', inline: 'nearest' })
  }, [pathname])
  return (
    // One row of tabs; on narrow screens it scrolls sideways instead of wrapping. The bottom line is an inset
    // shadow, not a border, so the active tab's underline is not clipped by the scroll box.
    <nav ref={nav} aria-label={section.label} className="mb-6 flex gap-x-1 overflow-x-auto shadow-[inset_0_-1px_0_var(--border)] [scrollbar-width:none] [&::-webkit-scrollbar]:hidden">
      {tabsFor(section.href, role).map(({ href, label, icon: Icon }) => {
        const active = inTab(pathname, href)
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
