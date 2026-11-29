import type { DocNode } from '../../editor/schema/model'

export type DiffRow = { kind: 'same' | 'added' | 'removed'; text: string }
type ChangedRow = DiffRow & { kind: 'added' | 'removed' }

/** Bounded LCS; for very large spans, match available lines in order. Every line, unchanged ones included. */
function alignLines(a: string[], b: string[]): DiffRow[] {
  const rows: DiffRow[] = []
  const same = (text: string) => rows.push({ kind: 'same', text })
  let start = 0, end = 0
  while (start < a.length && start < b.length && a[start] === b[start]) same(a[start++])
  while (end < a.length - start && end < b.length - start && a[a.length - 1 - end] === b[b.length - 1 - end]) end++
  const left = a.slice(start, a.length - end), right = b.slice(start, b.length - end)
  if (left.length * right.length <= 1_000_000) {
    const lcs = Array.from({ length: left.length + 1 }, () => new Uint32Array(right.length + 1))
    for (let i = left.length - 1; i >= 0; i--) for (let j = right.length - 1; j >= 0; j--) lcs[i][j] = left[i] === right[j] ? 1 + lcs[i + 1][j + 1] : Math.max(lcs[i + 1][j], lcs[i][j + 1])
    let i = 0, j = 0
    while (i < left.length || j < right.length) {
      if (i < left.length && j < right.length && left[i] === right[j]) { same(left[i]); i++; j++ }
      else if (j < right.length && (i === left.length || lcs[i][j + 1] >= lcs[i + 1][j])) rows.push({ kind: 'added', text: right[j++] })
      else rows.push({ kind: 'removed', text: left[i++] })
    }
  } else {
    const positions = new Map<string, number[]>()
    right.forEach((line, i) => { const list = positions.get(line) ?? []; list.push(i); positions.set(line, list) })
    const offsets = new Map<string, number>()
    let j = 0
    for (const line of left) {
      const list = positions.get(line) ?? []
      let offset = offsets.get(line) ?? 0
      while (offset < list.length && list[offset] < j) offset++
      offsets.set(line, offset)
      if (offset === list.length) { rows.push({ kind: 'removed', text: line }); continue }
      const match = list[offset]
      while (j < match) rows.push({ kind: 'added', text: right[j++] })
      j++
      same(line)
      offsets.set(line, offset + 1)
    }
    while (j < right.length) rows.push({ kind: 'added', text: right[j++] })
  }
  for (let i = a.length - end; i < a.length; i++) same(a[i])
  return rows
}

/** One column, Git style, from the older lines to the newer: in each changed run the removed lines come first. */
export function unifiedDiff(older: string[], newer: string[]): DiffRow[] {
  const out: DiffRow[] = []
  let removed: DiffRow[] = []
  let added: DiffRow[] = []
  const flush = () => {
    for (const row of removed) out.push(row)
    for (const row of added) out.push(row)
    removed = []
    added = []
  }
  for (const row of alignLines(older, newer)) {
    if (row.kind === 'removed') removed.push(row)
    else if (row.kind === 'added') added.push(row)
    else {
      flush()
      out.push(row)
    }
  }
  flush()
  return out
}

/** The changed lines alone. */
export function diffLines(a: string[], b: string[]): ChangedRow[] {
  return unifiedDiff(a, b).filter((row): row is ChangedRow => row.kind !== 'same')
}

export type DiffRun = { collapsed: boolean; rows: DiffRow[] }

/** Splits rows into shown runs (changes with `context` unchanged lines around them) and collapsed ones. */
export function collapseUnchanged(rows: DiffRow[], context = 3): DiffRun[] {
  const shown = new Array<boolean>(rows.length).fill(false)
  rows.forEach((row, i) => {
    if (row.kind === 'same') return
    for (let j = Math.max(0, i - context); j <= Math.min(rows.length - 1, i + context); j++) shown[j] = true
  })
  const runs: DiffRun[] = []
  rows.forEach((row, i) => {
    const last = runs[runs.length - 1]
    if (last && last.collapsed === !shown[i]) last.rows.push(row)
    else runs.push({ collapsed: !shown[i], rows: [row] })
  })
  return runs
}

type FormattedChar = { char: string; format: string }
type FormatChange = { text: string; before: string; after: string }

function formattedText(nodes: DocNode[]): { chars: FormattedChar[]; runs: { text: string; format: string; types: string }[] } {
  const chars: FormattedChar[] = []
  const runs: { text: string; format: string; types: string }[] = []
  const walk = (items: DocNode[]) => {
    for (const node of items) {
      if (node.type === 'text' && node.text) {
        const marks = [...(node.marks ?? [])].sort((a, b) => a.type.localeCompare(b.type))
        const format = marks.map((m) => m.type + (m.attrs ? ` ${JSON.stringify(Object.fromEntries(Object.entries(m.attrs).sort(([a], [b]) => a.localeCompare(b))))}` : '')).join('; ')
        runs.push({ text: node.text, format, types: marks.map((m) => m.type).join('; ') })
        for (const char of node.text) chars.push({ char, format })
      }
      if (node.content) walk(node.content)
    }
  }
  walk(nodes)
  return { chars, runs }
}

/** Compare marks on aligned text; inserted and removed characters do not imply formatting changes. */
export function formattingChanges(before: DocNode[], after: DocNode[]): FormatChange[] {
  const a = formattedText(before), b = formattedText(after)
  const matches: [number, number][] = []
  let start = 0, end = 0
  while (start < a.chars.length && start < b.chars.length && a.chars[start].char === b.chars[start].char) { matches.push([start, start]); start++ }
  while (end < a.chars.length - start && end < b.chars.length - start && a.chars[a.chars.length - 1 - end].char === b.chars[b.chars.length - 1 - end].char) end++
  const left = a.chars.slice(start, a.chars.length - end), right = b.chars.slice(start, b.chars.length - end)
  if (left.length * right.length <= 1_000_000) {
    const lcs = Array.from({ length: left.length + 1 }, () => new Uint32Array(right.length + 1))
    for (let i = left.length - 1; i >= 0; i--) for (let j = right.length - 1; j >= 0; j--) lcs[i][j] = left[i].char === right[j].char ? 1 + lcs[i + 1][j + 1] : Math.max(lcs[i + 1][j], lcs[i][j + 1])
    let i = 0, j = 0
    while (i < left.length && j < right.length) {
      if (left[i].char === right[j].char) { matches.push([start + i++, start + j++]) }
      else if (lcs[i + 1][j] >= lcs[i][j + 1]) i++
      else j++
    }
  } else {
    // Bound memory for large edits while retaining matching characters in order.
    const positions = new Map<string, number[]>()
    right.forEach((item, i) => { const list = positions.get(item.char) ?? []; list.push(i); positions.set(item.char, list) })
    const offsets = new Map<string, number>()
    let j = 0
    left.forEach((item, i) => {
      const list = positions.get(item.char) ?? []
      let offset = offsets.get(item.char) ?? 0
      while (offset < list.length && list[offset] < j) offset++
      if (offset < list.length) { j = list[offset] + 1; matches.push([start + i, start + list[offset]]); offset++ }
      offsets.set(item.char, offset)
    })
  }
  for (let i = end; i > 0; i--) matches.push([a.chars.length - i, b.chars.length - i])
  const changes: FormatChange[] = []
  let lastA = -2, lastB = -2, lastChanged = false
  for (const [i, j] of matches) {
    const x = a.chars[i], y = b.chars[j]
    if (x.format !== y.format) {
      const previous = changes[changes.length - 1]
      if (lastChanged && previous && i === lastA + 1 && j === lastB + 1 && previous.before === x.format && previous.after === y.format) previous.text += x.char
      else changes.push({ text: x.char, before: x.format, after: y.format })
    }
    lastChanged = x.format !== y.format
    lastA = i; lastB = j
  }
  // When a whole text run was replaced, still report changed attributes on
  // corresponding marks (for example, a renamed link with a new target).
  if (!changes.length && a.runs.length === b.runs.length) {
    for (let i = 0; i < a.runs.length; i++) {
      const x = a.runs[i], y = b.runs[i]
      if (x.types && x.types === y.types && x.format !== y.format) changes.push({ text: `${x.text} → ${y.text}`, before: x.format, after: y.format })
    }
  }
  return changes
}

export function describeStructure(nodes: DocNode[]): string {
  const walk = (items: DocNode[]): unknown[] => items.filter((node) => node.type !== 'text' && node.type !== 'hardBreak').map((node) => ({
    type: node.type,
    attrs: Object.fromEntries(Object.entries(node.attrs ?? {}).filter(([key]) => key !== 'id').sort(([a], [b]) => a.localeCompare(b))),
    content: walk(node.content ?? []),
  }))
  return JSON.stringify(walk(nodes))
}
