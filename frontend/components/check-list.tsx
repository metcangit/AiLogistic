/** A short scrollable list of checkboxes, used for a carrier's vehicle types and branches. */
export function CheckList({ label, options, value, onChange }: { label: string; options: { code: string; name?: string | null }[]; value: string[]; onChange: (v: string[]) => void }) {
  return (
    <fieldset className="grid gap-1">
      <legend className="mb-1 text-xs text-muted-foreground">{label}</legend>
      <div className="grid max-h-32 gap-1 overflow-y-auto rounded-md border p-2">
        {options.length === 0 && <span className="text-xs text-muted-foreground">None yet</span>}
        {options.map((o) => (
          <label key={o.code} className="flex items-center gap-2 text-sm">
            <input type="checkbox" className="size-4 accent-[var(--primary)]" checked={value.includes(o.code)}
              onChange={(e) => onChange(e.target.checked ? [...value, o.code] : value.filter((c) => c !== o.code))} />
            {o.name || o.code}
          </label>
        ))}
      </div>
    </fieldset>
  )
}
