// Helpers for turning form values into the API's PATCH format.

/** Empty text means "no value": send null so the API clears the field. */
export const blankToNull = (v: string) => (v.trim() === '' ? null : v.trim())

/** Keeps only fields the user changed, so an edit never overwrites someone else's change to another field. */
export function changedOnly<T extends object>(values: T, dirty: Partial<Record<keyof T, unknown>>): Partial<T> {
  const out: Partial<T> = {}
  for (const key of Object.keys(dirty) as (keyof T)[]) {
    if (dirty[key]) out[key] = values[key]
  }
  return out
}
