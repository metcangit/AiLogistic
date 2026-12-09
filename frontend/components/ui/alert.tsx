import * as React from 'react'
import { cn } from '@/lib/utils'

export function Alert({ className, tone = 'error', ...props }: React.ComponentProps<'div'> & { tone?: 'error' | 'info' }) {
  return (
    <div
      role={tone === 'error' ? 'alert' : 'status'}
      className={cn(
        'rounded-md border px-4 py-3 text-sm',
        tone === 'error' ? 'border-destructive/30 bg-destructive/8 text-destructive' : 'border-primary/25 bg-primary/6 text-foreground',
        className,
      )}
      {...props}
    />
  )
}
