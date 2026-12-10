// Reads the first sheet of an Excel (.xlsx) file, or a .csv file, into rows of text. No dependency: the zip is
// unpacked with the browser's own DecompressionStream, and the sheet XML is read with DOMParser.

export type Sheet = string[][]

// ---- zip ----

async function inflate(data: Uint8Array): Promise<Uint8Array> {
  const stream = new Blob([data as BlobPart]).stream().pipeThrough(new DecompressionStream('deflate-raw'))
  return new Uint8Array(await new Response(stream).arrayBuffer())
}

async function unzip(buf: ArrayBuffer): Promise<Map<string, () => Promise<string>>> {
  const v = new DataView(buf)
  const bytes = new Uint8Array(buf)
  let end = -1
  for (let i = buf.byteLength - 22; i >= Math.max(0, buf.byteLength - 65_557); i--) {
    if (v.getUint32(i, true) === 0x06054b50) { end = i; break }
  }
  if (end < 0) throw new Error('This is not an Excel (.xlsx) file.')
  const count = v.getUint16(end + 10, true)
  let at = v.getUint32(end + 16, true)
  const dec = new TextDecoder()
  const files = new Map<string, () => Promise<string>>()
  for (let n = 0; n < count; n++) {
    if (v.getUint32(at, true) !== 0x02014b50) throw new Error('The Excel file is damaged.')
    const method = v.getUint16(at + 10, true)
    const size = v.getUint32(at + 20, true)
    const nameLen = v.getUint16(at + 28, true)
    const extraLen = v.getUint16(at + 30, true)
    const commentLen = v.getUint16(at + 32, true)
    const local = v.getUint32(at + 42, true)
    const name = dec.decode(bytes.subarray(at + 46, at + 46 + nameLen))
    const start = local + 30 + v.getUint16(local + 26, true) + v.getUint16(local + 28, true)
    const raw = bytes.subarray(start, start + size)
    files.set(name, async () => dec.decode(method === 0 ? raw : await inflate(raw)))
    at += 46 + nameLen + extraLen + commentLen
  }
  return files
}

// ---- sheet ----

const xmlDoc = (s: string) => new DOMParser().parseFromString(s, 'application/xml')
const byTag = (el: Document | Element, tag: string) => Array.from(el.getElementsByTagName(tag))
const textOf = (el: Element) => byTag(el, 't').map((t) => t.textContent ?? '').join('')

/** Column letters of an A1 reference to a 0-based index: "C7" → 2. */
function colIndex(ref: string) {
  let n = 0
  for (const ch of ref.replace(/\d+$/, '')) n = n * 26 + (ch.charCodeAt(0) - 64)
  return n - 1
}

const BUILTIN_DATE = new Set([14, 15, 16, 17, 18, 19, 20, 21, 22, 45, 46, 47])

/** Excel stores dates as days since 1899-12-30; the wall-clock time is kept, without a time zone. */
function excelDate(serial: number) {
  const ms = Math.round((serial - 25569) * 86_400_000)
  const d = new Date(ms)
  const p = (x: number) => String(x).padStart(2, '0')
  const day = `${d.getUTCFullYear()}-${p(d.getUTCMonth() + 1)}-${p(d.getUTCDate())}`
  return Number.isInteger(serial) ? day : `${day} ${p(d.getUTCHours())}:${p(d.getUTCMinutes())}`
}

async function readXlsx(buf: ArrayBuffer): Promise<Sheet> {
  const files = await unzip(buf)
  const read = async (name: string) => (files.has(name) ? files.get(name)!() : null)

  // The first sheet, found through the workbook and its relationships.
  let sheetPath = 'xl/worksheets/sheet1.xml'
  const wb = await read('xl/workbook.xml')
  const rels = await read('xl/_rels/workbook.xml.rels')
  if (wb && rels) {
    const first = byTag(xmlDoc(wb), 'sheet')[0]
    const id = first?.getAttribute('r:id') ?? first?.getAttributeNS('http://schemas.openxmlformats.org/officeDocument/2006/relationships', 'id')
    const target = byTag(xmlDoc(rels), 'Relationship').find((r) => r.getAttribute('Id') === id)?.getAttribute('Target')
    if (target) sheetPath = target.startsWith('/') ? target.slice(1) : `xl/${target.replace(/^\.\//, '')}`
  }
  const sheet = await read(sheetPath)
  if (!sheet) throw new Error('The Excel file has no sheet.')

  const sharedXml = await read('xl/sharedStrings.xml')
  const shared = sharedXml ? byTag(xmlDoc(sharedXml), 'si').map(textOf) : []

  // Which cell styles are dates, so a date typed in Excel comes back as 2026-12-12 rather than 46368.
  const dateStyles = new Set<number>()
  const stylesXml = await read('xl/styles.xml')
  if (stylesXml) {
    const doc = xmlDoc(stylesXml)
    const custom = new Map(byTag(doc, 'numFmt').map((f) => [Number(f.getAttribute('numFmtId')), f.getAttribute('formatCode') ?? '']))
    const xfs = byTag(doc, 'cellXfs')[0]
    if (xfs) {
      Array.from(xfs.children).forEach((xf, i) => {
        const id = Number(xf.getAttribute('numFmtId') ?? 0)
        const code = (custom.get(id) ?? '').replace(/"[^"]*"|\[[^\]]*\]/g, '')
        if (BUILTIN_DATE.has(id) || /[dmyhs]/i.test(code)) dateStyles.add(i)
      })
    }
  }

  const rows: Sheet = []
  for (const row of byTag(xmlDoc(sheet), 'row')) {
    const r = Number(row.getAttribute('r') ?? rows.length + 1) - 1
    const out: string[] = []
    for (const c of byTag(row, 'c')) {
      const ref = c.getAttribute('r')
      const i = ref ? colIndex(ref) : out.length
      const t = c.getAttribute('t')
      const v = byTag(c, 'v')[0]?.textContent ?? ''
      let value: string
      if (t === 's') value = shared[Number(v)] ?? ''
      else if (t === 'inlineStr') value = textOf(c)
      else if (t === 'b') value = v === '1' ? 'TRUE' : 'FALSE'
      else if (t === 'str' || t === 'e') value = v
      else if (v !== '' && dateStyles.has(Number(c.getAttribute('s') ?? -1))) value = excelDate(Number(v))
      else value = v === '' ? '' : String(Number(v))
      out[i] = value.trim()
    }
    rows[r] = Array.from(out, (x) => x ?? '')
  }
  return Array.from(rows, (x) => x ?? [])
}

// ---- csv ----

function readCsv(text: string): Sheet {
  const rows: Sheet = []
  let row: string[] = []
  let cell = ''
  let quoted = false
  for (let i = 0; i < text.length; i++) {
    const ch = text[i]
    if (quoted) {
      if (ch === '"' && text[i + 1] === '"') { cell += '"'; i++ }
      else if (ch === '"') quoted = false
      else cell += ch
    } else if (ch === '"') quoted = true
    else if (ch === ',') { row.push(cell.trim()); cell = '' }
    else if (ch === '\n' || ch === '\r') {
      if (ch === '\r' && text[i + 1] === '\n') i++
      row.push(cell.trim()); rows.push(row); row = []; cell = ''
    } else cell += ch
  }
  if (cell || row.length) { row.push(cell.trim()); rows.push(row) }
  return rows
}

/** The first sheet of an .xlsx file, or a .csv file, as rows of trimmed text. */
export async function readSheet(file: File): Promise<Sheet> {
  if (/\.csv$/i.test(file.name)) return readCsv((await file.text()).replace(/^﻿/, ''))
  if (/\.xls$/i.test(file.name)) throw new Error('Old .xls files are not supported. Save the file as .xlsx in Excel and try again.')
  return readXlsx(await file.arrayBuffer())
}
