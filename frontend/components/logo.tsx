import { cn } from '@/lib/utils'

export function Logo({ className, light }: { className?: string; light?: boolean }) {
  return (
    <span className={cn('inline-flex items-center gap-2 font-semibold tracking-tight', className)}>
      <svg viewBox="0 0 24 24" className="size-6" aria-hidden>
        <rect width="24" height="24" rx="6" fill={light ? '#1e4c57' : '#0b6e6a'} />
        <path d="M6 16.5 10 7.5h1.6l4 9" stroke="#fff" strokeWidth="1.8" fill="none" strokeLinecap="round" strokeLinejoin="round" />
        <circle cx="17.6" cy="8.4" r="1.6" fill="#7fd3c9" />
      </svg>
      <span>AI Logistic</span>
    </span>
  )
}
