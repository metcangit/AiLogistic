import { ApiError } from '@/lib/api'
import { Alert } from './ui/alert'
import { NoAccess } from './app-shell'

export function LoadingRows({ rows = 5 }: { rows?: number }) {
  return (
    <div className="grid gap-2" aria-busy aria-label="Loading">
      {Array.from({ length: rows }, (_, i) => (
        <div key={i} className="h-11 animate-pulse rounded-md bg-muted" />
      ))}
    </div>
  )
}

export function QueryError({ error, what }: { error: unknown; what: string }) {
  if (error instanceof ApiError && error.status === 403) return <NoAccess what={what} />
  if (error instanceof ApiError && error.status === 404) {
    return <Alert>This record doesn’t exist. It may have been entered with a wrong code.</Alert>
  }
  return <Alert>{error instanceof Error ? error.message : 'Something went wrong while loading.'}</Alert>
}

/** Turns an API error from a save into a sentence for the form. */
export function saveErrorMessage(error: unknown) {
  if (error instanceof ApiError) {
    if (error.status === 403) return error.message === 'Forbidden' ? 'You don’t have permission to make this change.' : error.message
    if (error.status === 409 && error.message === 'Conflict') return 'A record with these details already exists.'
    return error.message
  }
  return 'Can’t reach the server. Check that the API is running.'
}
