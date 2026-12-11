'use client'

import { Moon, Sun } from 'lucide-react'
import { themeStorageKey } from '@/lib/theme'

export function ThemeToggle() {
  function toggleTheme() {
    const root = document.documentElement
    const theme = root.dataset.theme === 'dark' ? 'light' : 'dark'
    root.dataset.theme = theme
    try {
      localStorage.setItem(themeStorageKey, theme)
    } catch {
      // The toggle still works for this page when storage is unavailable.
    }
  }

  return (
    <button type="button" onClick={toggleTheme}
      className="w-fit rounded-md px-3 py-2 text-sm text-inherit hover:bg-current/5 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-current">
      <span className="flex items-center gap-3 dark:hidden"><Moon aria-hidden className="size-4" /> Dark mode</span>
      <span className="hidden items-center gap-3 dark:flex"><Sun aria-hidden className="size-4" /> Light mode</span>
    </button>
  )
}
