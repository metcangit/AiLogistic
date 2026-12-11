'use client'

import { Paged } from '@/components/list-toolbar'
import { useRef, useState } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import { Download, Upload } from 'lucide-react'
import { Button } from './ui/button'
import { Note, problem, SidePanel } from './bookings/parts'
import { readSheet } from '@/lib/xlsx-read'
import { downloadXlsx } from '@/lib/xlsx'
import type { ImportSpec, Row } from '@/lib/import-specs'

/** The most rows one file may hold; each row is a separate request to the API. */
const MAX_ROWS = 1000

type Parsed = { line: number; label: string; body?: unknown; error?: string }
type Result = { line: number; label: string; error?: string }

/** "Import" button plus its panel: template, file, check, import, results. */
export function ImportButton<B>({ spec }: { spec: ImportSpec<B> }) {
  const [open, setOpen] = useState(false)
  return (
    <>
      <Button variant="outline" aria-label="Import from Excel" onClick={() => setOpen(true)}><Upload /><span>Import<span className="hidden sm:inline"> from Excel</span></span></Button>
      {open && <ImportPanel spec={spec} onClose={() => setOpen(false)} />}
    </>
  )
}

function ImportPanel<B>({ spec, onClose }: { spec: ImportSpec<B>; onClose: () => void }) {
  const qc = useQueryClient()
  const input = useRef<HTMLInputElement>(null)
  const [file, setFile] = useState<string | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [rows, setRows] = useState<Parsed[] | null>(null)
  const [progress, setProgress] = useState<number | null>(null)
  const [results, setResults] = useState<Result[] | null>(null)
  const ready = rows?.filter((r) => !r.error) ?? []
  const bad = rows?.filter((r) => r.error) ?? []

  const template = () => downloadXlsx(`${spec.name}-template`, spec.sheet, spec.columns.map((c) => ({ header: c.header, value: () => null, width: Math.max(14, c.header.length + 4) })), [])

  const choose = async (f: File | undefined) => {
    setError(null); setRows(null); setResults(null)
    if (!f) return
    setFile(f.name)
    try {
      const sheet = await readSheet(f)
      const headerAt = sheet.findIndex((r) => r.some((c) => c !== ''))
      if (headerAt < 0) throw new Error('The file is empty.')
      const head = sheet[headerAt].map((h) => h.toLowerCase().replace(/\s*\*$/, ''))
      const index = new Map(spec.columns.map((c) => [c.header, head.indexOf(c.header.toLowerCase())]))
      const missing = spec.columns.filter((c) => c.required && index.get(c.header)! < 0).map((c) => c.header)
      if (missing.length) throw new Error(`The first row needs these column headings: ${missing.join(', ')}. Start from the template.`)
      const data = sheet
        .map((cells, i) => ({ line: i + 1, cells }))
        .slice(headerAt + 1)
        .filter((r) => r.cells.some((c) => c !== ''))
      if (data.length === 0) throw new Error('The file has headings but no rows to import.')
      if (data.length > MAX_ROWS) throw new Error(`The file has ${data.length} rows. Import at most ${MAX_ROWS} at a time.`)
      setRows(data.map(({ line, cells }) => {
        const row: Row = Object.fromEntries(spec.columns.map((c) => [c.header, index.get(c.header)! >= 0 ? (cells[index.get(c.header)!] ?? '') : '']))
        const label = spec.label(row) || `Row ${line}`
        const empty = spec.columns.filter((c) => c.required && !row[c.header]).map((c) => c.header)
        if (empty.length) return { line, label, error: `Fill in ${empty.join(', ')}.` }
        const out = spec.parse(row)
        return typeof out === 'string' ? { line, label, error: out } : { line, label, body: out }
      }))
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e))
    } finally {
      if (input.current) input.current.value = ''
    }
  }

  const run = async () => {
    const done: Result[] = []
    setProgress(0)
    // One at a time, in file order, so the results line up with the rows and the API is not flooded.
    for (const r of ready) {
      try {
        await spec.send(r.body as B)
        done.push({ line: r.line, label: r.label })
      } catch (e) {
        done.push({ line: r.line, label: r.label, error: problem(e) })
      }
      setProgress(done.length)
    }
    setResults(done)
    setProgress(null)
    await qc.invalidateQueries()
  }

  const failed = results?.filter((r) => r.error) ?? []
  const added = (results?.length ?? 0) - failed.length

  return (
    <SidePanel title={`Import ${spec.sheet.toLowerCase()}`} onClose={progress !== null ? () => {} : onClose}>
      <div className="grid gap-5 text-sm">
        <section className="grid gap-2">
          <h3 className="font-semibold">1. Fill in the template</h3>
          <p className="text-muted-foreground">One row per {spec.noun}. Keep the headings in the first row. Each row is added as a new {spec.noun}; existing ones are not changed.</p>
          <div className="overflow-x-auto rounded-md border">
            <table className="w-full text-left text-xs">
              <thead className="bg-muted/50 text-muted-foreground"><tr><th className="px-3 py-2 font-medium">Column</th><th className="px-3 py-2 font-medium">What to enter</th></tr></thead>
              <tbody className="divide-y">
                {spec.columns.map((c) => (
                  <tr key={c.header}>
                    <td className="whitespace-nowrap px-3 py-2 align-top font-medium">{c.header}{c.required && <span className="text-destructive" title="Required"> *</span>}</td>
                    <td className="px-3 py-2 text-muted-foreground">{c.help}{c.example && <> For example <span className="text-foreground">{c.example}</span>.</>}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          <Button variant="outline" className="w-fit" onClick={template}><Download /> Download template</Button>
        </section>

        <section className="grid gap-2">
          <h3 className="font-semibold">2. Choose the file</h3>
          <input ref={input} type="file" accept=".xlsx,.csv,application/vnd.openxmlformats-officedocument.spreadsheetml.sheet,text/csv" className="sr-only" id={`import-${spec.name}`}
            onChange={(e) => choose(e.target.files?.[0])} disabled={progress !== null} />
          <div className="flex flex-wrap items-center gap-3">
            <Button asChild variant="outline" disabled={progress !== null}><label htmlFor={`import-${spec.name}`} className="cursor-pointer"><Upload /> Choose Excel file</label></Button>
            <span className="text-muted-foreground">{file ?? '.xlsx or .csv'}</span>
          </div>
          {error && <Note tone="error">{error}</Note>}
        </section>

        {rows && !results && (
          <section className="grid gap-2">
            <h3 className="font-semibold">3. Check and import</h3>
            <p>{ready.length} of {rows.length} {rows.length === 1 ? 'row is' : 'rows are'} ready.{bad.length > 0 && ' Rows with a problem are skipped; fix them in the file and import it again, or import the ready rows now.'}</p>
            {bad.length > 0 && <Problems items={bad} />}
            <Button className="w-fit" disabled={ready.length === 0 || progress !== null} onClick={run}>
              {progress !== null ? `Importing ${progress} of ${ready.length}…` : `Import ${ready.length} ${ready.length === 1 ? 'row' : 'rows'}`}
            </Button>
          </section>
        )}

        {results && (
          <section className="grid gap-2">
            <h3 className="font-semibold">Done</h3>
            <Note tone={failed.length || bad.length ? 'error' : 'good'}>
              {added} {added === 1 ? spec.noun : spec.nouns} added.
              {failed.length > 0 && ` ${failed.length} not added.`}
              {bad.length > 0 && ` ${bad.length} skipped before import.`}
            </Note>
            {failed.length > 0 && <Problems items={failed} />}
            <div className="flex gap-2">
              <Button variant="outline" onClick={() => { setRows(null); setResults(null); setFile(null) }}>Import another file</Button>
              <Button onClick={onClose}>Close</Button>
            </div>
          </section>
        )}
      </div>
    </SidePanel>
  )
}

function Problems({ items }: { items: { line: number; label: string; error?: string }[] }) {
  return (
    <Paged rows={items} hideSingle noun="rows">{(pageItems) => (
    <ul className="grid gap-1 rounded-md border p-2 text-xs">
      {pageItems.map((r) => (
        <li key={r.line}><span className="font-medium">Row {r.line}</span> · {r.label}: <span className="text-destructive">{r.error}</span></li>
      ))}
    </ul>
    )}</Paged>
  )
}
