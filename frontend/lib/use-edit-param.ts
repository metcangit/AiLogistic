'use client'

import { useEffect, useRef } from 'react'

/** Opens a detail page's edit form when the page was reached through a list's Edit button (…?edit=1). Runs once,
 * as soon as `ready` (the record has loaded and the person may edit it). */
export function useEditParam(ready: boolean, open: () => void) {
  const done = useRef(false)
  useEffect(() => {
    if (done.current || !ready) return
    done.current = true
    if (new URLSearchParams(window.location.search).has('edit')) open()
  }, [ready, open])
}
