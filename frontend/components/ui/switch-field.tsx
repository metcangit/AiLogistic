import * as React from 'react'
import { cn } from '@/lib/utils'

/** Native checkbox styled as a switch, so it works with react-hook-form's register(). */
export const SwitchField = React.forwardRef<HTMLInputElement, React.ComponentProps<'input'> & { label: React.ReactNode; hint?: string }>(
  function SwitchField({ label, hint, className, id, ...props }, ref) {
    return (
      <label htmlFor={id} className={cn('flex cursor-pointer items-start justify-between gap-4 rounded-md border bg-card p-3', className)}>
        <span className="grid gap-0.5">
          <span className="text-sm font-medium">{label}</span>
          {hint && <span className="text-xs text-muted-foreground">{hint}</span>}
        </span>
        <input
          ref={ref}
          id={id}
          type="checkbox"
          role="switch"
          className="peer relative mt-0.5 h-5 w-9 shrink-0 cursor-pointer appearance-none rounded-full bg-input transition-colors before:absolute before:left-0.5 before:top-0.5 before:size-4 before:rounded-full before:bg-white before:shadow before:transition-transform checked:bg-primary checked:before:translate-x-4 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2"
          {...props}
        />
      </label>
    )
  },
)
