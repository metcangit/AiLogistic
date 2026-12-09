import { formatDate } from '@/lib/utils'
import { Card, CardContent } from './ui/card'

export function DetailList({ items }: { items: [string, React.ReactNode][] }) {
  return (
    <dl className="grid gap-x-6 gap-y-4 sm:grid-cols-2">
      {items.map(([label, value]) => (
        <div key={label} className="grid gap-1">
          <dt className="text-xs text-muted-foreground">{label}</dt>
          <dd className="text-sm">{value === null || value === undefined || value === '' ? '—' : value}</dd>
        </div>
      ))}
    </dl>
  )
}

export function AuditCard({
  record,
}: {
  record: { code: string; createdBy?: string | null; updatedBy?: string | null; createdAt?: string; updatedAt?: string }
}) {
  return (
    <Card className="h-fit">
      <CardContent className="grid gap-4">
        <h2 className="text-sm font-semibold">Record</h2>
        <dl className="grid gap-3 text-sm">
          {(
            [
              ['Code', <span key="c" className="font-mono text-xs">{record.code}</span>],
              ['Created', formatDate(record.createdAt)],
              ['Created by', record.createdBy],
              ['Last changed', formatDate(record.updatedAt)],
              ['Changed by', record.updatedBy],
            ] as [string, React.ReactNode][]
          ).map(([k, v]) => (
            <div key={k} className="grid gap-0.5">
              <dt className="text-xs text-muted-foreground">{k}</dt>
              <dd className="break-all">{v || '—'}</dd>
            </div>
          ))}
        </dl>
      </CardContent>
    </Card>
  )
}
