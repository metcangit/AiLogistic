'use client'

import Link from 'next/link'
import { usePathname, useRouter } from 'next/navigation'
import { useEffect, useState } from 'react'
import { Database, LogOut, Menu, X, Truck, Inbox, CalendarRange, Settings, ExternalLink } from 'lucide-react'
import { useAuth } from '@/lib/auth'
import { can, ROLE_LABEL } from '@/lib/permissions'
import { cn } from '@/lib/utils'
import { Logo } from './logo'
import { SectionTabs, sectionOf, tabsFor } from './masters'
import { ThemeToggle } from './theme-toggle'

const NAV = [
  { href: '/bookings', label: 'Bookings', icon: Truck, permission: 'bookings:read' },
  { href: '/my-bids', label: 'My offers', icon: Inbox, permission: 'bids:read_own', unless: 'bookings:read' },
  { href: '/vehicle-capacity', label: 'Vehicle capacity', icon: CalendarRange, permission: 'capacities:read' },
]

export function AppShell({ children }: { children: React.ReactNode }) {
  const { status, signedOutByUser, user, logout, branches, activeBranch, switchBranch } = useAuth()
  const router = useRouter()
  const pathname = usePathname()
  const [open, setOpen] = useState(false)

  useEffect(() => {
    if (status !== 'signed-out') return
    // Expired session: come back here after signing in. Pressed Sign out: start fresh.
    router.replace(signedOutByUser ? '/login' : `/login?next=${encodeURIComponent(pathname)}`)
  }, [status, signedOutByUser, pathname, router])

  useEffect(() => setOpen(false), [pathname])

  if (status !== 'signed-in' || !user) {
    return (
      <div className="grid min-h-dvh place-items-center text-sm text-muted-foreground" aria-busy>
        Loading your session…
      </div>
    )
  }

  // Staff work from Bookings; the vendor inbox is only for vendor accounts.
  const items = NAV.filter((n) => can(user.role, n.permission) && !('unless' in n && can(user.role, n.unless as string)))
  const section = sectionOf(pathname)
  const fullHeight = pathname === '/twitter'
  if (tabsFor('/masters', user.role).length > 0) items.push({ href: '/masters', label: 'Masters', icon: Database, permission: '' })
  if (tabsFor('/settings', user.role).length > 0) items.push({ href: '/settings', label: 'Settings', icon: Settings, permission: '' })
  items.push({ href: '/twitter', label: 'Twitter', icon: ExternalLink, permission: '' })

  const sidebar = (
    <nav className="flex h-full flex-col gap-6 bg-sidebar p-4 text-sidebar-foreground">
      <Logo light className="px-2 pt-1 text-white" />
      {branches.length > 0 && (
        <label className="grid gap-1.5 px-2">
          <span className="text-xs">Working branch</span>
          <select
            value={activeBranch?.code ?? ''}
            onChange={(e) => switchBranch(e.target.value)}
            className="h-9 rounded-md border border-white/15 bg-sidebar-active px-2 text-sm text-white focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[#7fd3c9]"
          >
            {!activeBranch && <option value="">Choose a branch</option>}
            {branches.map((b) => (
              <option key={b.code} value={b.code}>
                {b.name || b.code}
                {b.isDefault ? ' (default)' : ''}
              </option>
            ))}
          </select>
        </label>
      )}
      <ul className="grid gap-1">
        {items.map(({ href, label, icon: Icon }) => {
          const active = section ? section.href === href : pathname === href || pathname.startsWith(`${href}/`)
          return (
            <li key={href}>
              <Link
                href={href}
                aria-current={active ? 'page' : undefined}
                className={cn(
                  'flex items-center gap-3 rounded-md px-3 py-2 text-sm transition-colors hover:bg-sidebar-active hover:text-white focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[#7fd3c9]',
                  active && 'bg-sidebar-active font-medium text-white',
                )}
              >
                <Icon className="size-4" />
                {label}
              </Link>
            </li>
          )
        })}
      </ul>
      <div className="mt-auto grid gap-1 border-t border-white/10 pt-4">
        <ThemeToggle />
        <Link
          href="/account"
          className={cn(
            'flex items-center gap-3 rounded-md px-3 py-2 hover:bg-sidebar-active focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[#7fd3c9]',
            pathname === '/account' && 'bg-sidebar-active',
          )}
        >
          <span className="grid size-8 place-items-center rounded-full bg-[#1e4c57] text-xs font-semibold text-white">
            {initials(user.fullName || user.username)}
          </span>
          <span className="grid min-w-0 text-left">
            <span className="truncate text-sm text-white">{user.fullName || user.username}</span>
            <span className="text-xs">{ROLE_LABEL[user.role] ?? user.role}</span>
          </span>
        </Link>
        <button
          onClick={() => logout()}
          className="flex items-center gap-3 rounded-md px-3 py-2 text-sm hover:bg-sidebar-active hover:text-white focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[#7fd3c9]"
        >
          <LogOut className="size-4" />
          Sign out
        </button>
      </div>
    </nav>
  )

  return (
    <div className={cn('lg:grid lg:grid-cols-[240px_1fr]', fullHeight ? 'flex h-dvh flex-col overflow-hidden' : 'min-h-dvh')}>
      <aside className="sticky top-0 hidden h-dvh lg:block">{sidebar}</aside>

      <header className="sticky top-0 z-30 flex items-center justify-between bg-sidebar px-4 py-3 lg:hidden">
        <Logo light className="text-white" />
        <button onClick={() => setOpen(true)} className="rounded-md p-1.5 text-white" aria-label="Open menu">
          <Menu className="size-5" />
        </button>
      </header>
      {open && (
        <div className="fixed inset-0 z-40 lg:hidden" role="dialog" aria-modal>
          <div className="absolute inset-0 bg-black/40" onClick={() => setOpen(false)} />
          <div className="absolute inset-y-0 left-0 w-64 animate-in slide-in-from-left">
            {sidebar}
            <button onClick={() => setOpen(false)} className="absolute right-3 top-4 text-white" aria-label="Close menu">
              <X className="size-5" />
            </button>
          </div>
        </div>
      )}

      <main className={cn('w-full min-w-0', fullHeight
        ? 'flex min-h-0 flex-1 flex-col'
        : 'mx-auto max-w-6xl p-4 sm:p-6 lg:p-8')}>
        {section && <SectionTabs section={section} role={user.role} />}
        {children}
      </main>
    </div>
  )
}

function initials(name: string) {
  return name
    .split(/\s+/)
    .filter(Boolean)
    .slice(0, 2)
    .map((w) => w[0]!.toUpperCase())
    .join('')
}

export function PageHeader({
  title,
  description,
  back,
  actions,
}: {
  title: React.ReactNode
  description?: React.ReactNode
  back?: { href: string; label: string }
  actions?: React.ReactNode
}) {
  return (
    <div className="mb-6 grid gap-2">
      {back && (
        <Link href={back.href} className="w-fit text-sm text-muted-foreground hover:text-foreground">
          ‹ {back.label}
        </Link>
      )}
      <div className="flex flex-wrap items-end justify-between gap-3">
        {/* The text block shrinks so the actions stay top right even under a long description; they wrap below only on narrow screens. */}
        <div className="grid min-w-0 flex-1 basis-72 gap-1">
          <h1 className="text-2xl font-semibold tracking-tight">{title}</h1>
          {description && <p className="text-sm text-muted-foreground">{description}</p>}
        </div>
        {actions && <div className="flex max-w-full shrink-0 flex-wrap gap-2">{actions}</div>}
      </div>
    </div>
  )
}

export function NoAccess({ what }: { what: string }) {
  return (
    <div className="rounded-lg border border-dashed p-10 text-center text-sm text-muted-foreground">
      Your role can’t {what}. Ask an administrator if you need access.
    </div>
  )
}

