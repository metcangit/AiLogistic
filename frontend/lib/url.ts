/**
 * Changes the address of the current page (filters, tabs, open panel) without a server round trip.
 * Next keeps useSearchParams in step with history.pushState. router.push is not used for this because,
 * in a production build of Next 16, a page first opened with a query string (e.g. /bookings?request=BKR-000005)
 * drops every router.push to the same page with other parameters: the panel would not close and
 * "Copy as new request" would do nothing.
 */
export function pushQuery(path: string, params: URLSearchParams) {
  const query = params.toString()
  window.history.pushState(null, '', query ? `${path}?${query}` : path)
}
