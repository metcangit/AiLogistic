/** YYYY-MM-DD in the browser's time zone, `offset` days from today, so "today" matches what the user sees. */
export function isoDay(offset = 0) {
  const d = new Date()
  d.setDate(d.getDate() + offset)
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`
}

/** Default window for date filters: this many days back and ahead of today. */
export const FILTER_WINDOW_DAYS = 30
