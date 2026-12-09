import * as React from 'react'
import { cva, type VariantProps } from 'class-variance-authority'
import { cn } from '@/lib/utils'

const badgeVariants = cva('inline-flex items-center gap-1.5 rounded-full px-2 py-0.5 text-xs font-medium', {
  variants: {
    variant: {
      active: 'bg-success/12 text-success',
      inactive: 'bg-muted text-muted-foreground',
      outline: 'border text-foreground',
    },
  },
  defaultVariants: { variant: 'outline' },
})

export function Badge({ className, variant, ...props }: React.ComponentProps<'span'> & VariantProps<typeof badgeVariants>) {
  return <span className={cn(badgeVariants({ variant }), className)} {...props} />
}

export function StatusBadge({ active }: { active?: boolean | null }) {
  const on = active !== false
  return (
    <Badge variant={on ? 'active' : 'inactive'}>
      <span className={cn('size-1.5 rounded-full', on ? 'bg-success' : 'bg-muted-foreground/60')} />
      {on ? 'Active' : 'Inactive'}
    </Badge>
  )
}
