// Screens say "offer" where the API and database say "bid". Text that comes from the API (history lines,
// error messages, allocation criteria) and bid codes are reworded here just before they are shown.

const WORDS: [RegExp, string][] = [
  [/\bBidding\b/g, 'Offers'],
  [/\bbidding\b/g, 'offers'],
  [/\bBids\b/g, 'Offers'],
  [/\bbids\b/g, 'offers'],
  [/\bBid\b/g, 'Offer'],
  [/\bbid\b/g, 'offer'],
  [/\bBID-(\d+)/g, 'OFR-$1'],
]

/** The same text with "bid" said as "offer". */
export function offerWords(text: string): string
export function offerWords(text: string | null | undefined): string | null | undefined
export function offerWords(text: string | null | undefined) {
  if (!text) return text
  return WORDS.reduce((s, [re, to]) => s.replace(re, to), text)
}

/** A bid code as shown on screen: BID-000013 → OFR-000013. */
export const offerCode = (code: string | null | undefined) => (code ?? '').replace(/^BID-/, 'OFR-')
