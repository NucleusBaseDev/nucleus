// A version comparison as one tree: the older and newer documents merged, with
// a list of what changed and where. The diff view renders the merged tree as an
// ordinary page and decorates it (editor/diffMarks).

import { getSchema } from '@tiptap/core'
import type { Schema } from '@tiptap/pm/model'
import { docToEditor } from '../../editor/mapping'
import { schemaExtensions } from '../../editor/schema'
import type { Doc, DocMark, DocNode } from '../../editor/schema/model'

export type ChangeKind = 'added' | 'removed' | 'formatted' | 'changed'

/**
 * One change in the merged tree. `path` is the child indices from the root to a
 * block; `from` and `to`, where given, are editor offsets inside that block's
 * text. Without them the whole block was added or removed.
 */
export type DiffMark =
  | { kind: 'added' | 'removed'; path: number[]; from?: number; to?: number }
  | { kind: 'formatted'; path: number[]; from: number; to: number; note: string }
  | { kind: 'changed'; path: number[]; note: string }

export type DocDiff = { content: DocNode[]; marks: DiffMark[] }

const TEXT_BLOCKS = new Set(['paragraph', 'heading', 'codeBlock', 'htmlBlock', 'toggleSummary', 'tableCell', 'tableHeader'])
// Blocks with nothing inside to compare: a change replaces them.
const ATOMS = new Set(['image', 'attachment', 'videoEmbed', 'horizontalRule'])
// Above this many cells, a pair of sequences is first split at what each side holds once.
const LIMIT = 1_000_000
// How far a removed block looks for the rewritten one among those that arrived.
const REWRITE_REACH = 50
// By word, in languages written without spaces too; never inside an emoji.
const WORDS = new Intl.Segmenter(undefined, { granularity: 'word' })

let schema: Schema | undefined

/** A tree in the schema's own form, so both sides spell defaults alike. */
function normalize(doc: Doc): DocNode[] {
  const [first, ...rest] = doc.content
  // An empty tree and one blank line read the same.
  if (!first || (!rest.length && first.type === 'paragraph' && !first.content?.length)) return []
  schema ??= getSchema(schemaExtensions())
  return (schema.nodeFromJSON(docToEditor(doc)).toJSON() as { content?: DocNode[] }).content ?? []
}

const sorted = (attrs: Record<string, unknown> | undefined) =>
  Object.entries(attrs ?? {})
    .filter(([key, value]) => key !== 'id' && value !== null && value !== undefined)
    .sort(([a], [b]) => a.localeCompare(b))
const attrsKey = (n: DocNode) => JSON.stringify(sorted(n.attrs))
const marksKey = (marks: DocMark[] | undefined) => JSON.stringify((marks ?? []).map((m) => [m.type, sorted(m.attrs)]).sort())

const signatures = new WeakMap<DocNode, string>()
// Nested arrays, written out once: a string built from the children's strings would double its escapes at every level.
const shape = (n: DocNode): unknown[] => [n.type, sorted(n.attrs), n.text ?? '', marksKey(n.marks), (n.content ?? []).map(shape)]
/** Everything about a node but its block ids. */
function signature(n: DocNode): string {
  let s = signatures.get(n)
  if (s === undefined) signatures.set(n, (s = JSON.stringify(shape(n))))
  return s
}

// The runs of one block's text join up, so a mark never splits a word; blocks, chips and breaks keep words apart.
const textOf = (n: DocNode): string => n.text ?? n.content?.map(textOf).join(TEXT_BLOCKS.has(n.type) ? '' : ' ') ?? ' '

const words = new WeakMap<DocNode, Set<string>>()
function wordsOf(n: DocNode): Set<string> {
  let set = words.get(n)
  if (!set) words.set(n, (set = new Set([...WORDS.segment(textOf(n))].flatMap((s) => (s.isWordLike ? [s.segment] : [])))))
  return set
}

/** How alike two blocks of one type read (0 to 1), by the words they share. */
function similarity(a: DocNode, b: DocNode): number {
  const [x, y] = [wordsOf(a), wordsOf(b)]
  if (!x.size || !y.size) return 0
  let shared = 0
  for (const w of x) if (y.has(w)) shared++
  return (2 * shared) / (x.size + y.size)
}

type Step = { a?: number; b?: number }
/** How an item may be recognised on the other side, best first. */
type Keys<T> = ((x: T) => string | undefined)[]
type Score<T> = (x: T, y: T) => number

/** Matching items whose key each side holds once: the longest run of them that is in order on both. */
function anchors<T>(a: T[], b: T[], score: Score<T>, keys: Keys<T>): [number, number][] {
  const found = new Map<number, number>()
  for (const key of keys) {
    // Where each key is, or -1 when it repeats.
    const once = (list: T[]) => {
      const at = new Map<string, number>()
      list.forEach((x, i) => {
        const k = key(x)
        if (k !== undefined) at.set(k, at.has(k) ? -1 : i)
      })
      return at
    }
    const right = once(b)
    for (const [k, i] of once(a)) {
      const j = right.get(k) ?? -1
      if (i >= 0 && j >= 0 && !found.has(i) && score(a[i], b[j]) > 0) found.set(i, j)
    }
  }
  // The longest increasing run of the other side's positions.
  const pairs = [...found].sort(([x], [y]) => x - y)
  const tails: number[] = []
  const before: number[] = []
  pairs.forEach(([, j], n) => {
    let low = 0
    let high = tails.length
    while (low < high) {
      const middle = (low + high) >> 1
      if (pairs[tails[middle]][1] < j) low = middle + 1
      else high = middle
    }
    before[n] = low ? tails[low - 1] : -1
    tails[low] = n
  })
  const run: [number, number][] = []
  for (let n = tails.at(-1) ?? -1; n >= 0; n = before[n]) run.push(pairs[n])
  return run.reverse()
}

/**
 * Aligns two sequences by the best-scoring common subsequence (`score` 0: no
 * match), removals before additions. Very long ones keep their common ends and
 * are split at their anchors; with none, the middle is replaced.
 */
function align<T>(a: T[], b: T[], score: Score<T>, keys: Keys<T>): Step[] {
  const n = a.length
  const m = b.length
  let start = 0
  let end = 0
  // The ends are only fixed when the whole is too large to search.
  if (n * m > LIMIT) {
    while (start < n && start < m && score(a[start], b[start]) > 0) start++
    while (end < n - start && end < m - start && score(a[n - 1 - end], b[m - 1 - end]) > 0) end++
  }
  const steps: Step[] = []
  for (let i = 0; i < start; i++) steps.push({ a: i, b: i })
  const rows = n - start - end
  const cols = m - start - end
  if (rows * cols <= LIMIT) {
    const best = Array.from({ length: rows + 1 }, () => new Float64Array(cols + 1))
    const at = (i: number, j: number) => score(a[start + i], b[start + j])
    for (let i = rows - 1; i >= 0; i--) {
      for (let j = cols - 1; j >= 0; j--) {
        const s = at(i, j)
        best[i][j] = Math.max(best[i + 1][j], best[i][j + 1], s > 0 ? s + best[i + 1][j + 1] : 0)
      }
    }
    let i = 0
    let j = 0
    while (i < rows || j < cols) {
      const s = i < rows && j < cols ? at(i, j) : 0
      if (s > 0 && best[i][j] === s + best[i + 1][j + 1]) steps.push({ a: start + i++, b: start + j++ })
      else if (i < rows && (j === cols || best[i + 1][j] >= best[i][j + 1])) steps.push({ a: start + i++ })
      else steps.push({ b: start + j++ })
    }
  } else {
    const [left, right] = [a.slice(start, n - end), b.slice(start, m - end)]
    const run = anchors(left, right, score, keys)
    if (run.length) {
      let i = 0
      let j = 0
      for (const [x, y] of [...run, [rows, cols]]) {
        for (const s of align(left.slice(i, x), right.slice(j, y), score, keys)) {
          steps.push({ a: s.a === undefined ? undefined : start + i + s.a, b: s.b === undefined ? undefined : start + j + s.b })
        }
        if (x < rows) steps.push({ a: start + x, b: start + y })
        i = x + 1
        j = y + 1
      }
    } else {
      for (let i = 0; i < rows; i++) steps.push({ a: start + i })
      for (let j = 0; j < cols; j++) steps.push({ b: start + j })
    }
  }
  for (let k = end; k > 0; k--) steps.push({ a: n - k, b: m - k })
  return steps
}

type Pair = [older: DocNode | null, newer: DocNode | null]

const blockKeys: Keys<DocNode> = [(n) => n.attrs?.id as string | undefined, signature]

/** Pairs two block lists along their matches; `between` pairs what lies from one match to the next. */
function pairAlong(a: DocNode[], b: DocNode[], score: Score<DocNode>, between: (gone: DocNode[], came: DocNode[]) => Pair[]): Pair[] {
  const out: Pair[] = []
  let gone: DocNode[] = []
  let came: DocNode[] = []
  const flush = () => {
    for (const pair of between(gone, came)) out.push(pair)
    gone = []
    came = []
  }
  for (const s of align(a, b, score, blockKeys)) {
    if (s.a !== undefined && s.b !== undefined) {
      flush()
      out.push([a[s.a], b[s.b]])
    } else if (s.a !== undefined) gone.push(a[s.a])
    else came.push(b[s.b!])
  }
  flush()
  return out
}

/** Between two matches, blocks of one type that still read alike are one rewritten block. */
function rewritten(gone: DocNode[], came: DocNode[]): Pair[] {
  const out: Pair[] = []
  let i = 0
  let j = 0
  gone.forEach((x, at) => {
    if (ATOMS.has(x.type)) return
    for (let match = j; match < Math.min(came.length, j + REWRITE_REACH); match++) {
      if (came[match].type !== x.type || similarity(x, came[match]) < 0.3) continue
      while (i < at) out.push([gone[i++], null])
      while (j < match) out.push([null, came[j++]])
      out.push([gone[i++], came[j++]])
      return
    }
  })
  while (i < gone.length) out.push([gone[i++], null])
  while (j < came.length) out.push([null, came[j++]])
  return out
}

/** The blocks of two lists side by side: the same block (by id, or word for word), a rewritten one, or one side only. */
const pairBlocks = (a: DocNode[], b: DocNode[]) =>
  pairAlong(
    a,
    b,
    (x, y) => {
      if (x.type !== y.type) return 0
      if (x.attrs?.id && x.attrs.id === y.attrs?.id) return 3
      return signature(x) === signature(y) ? 2 : 0
    },
    rewritten,
  )

/** A row's cells stay in their columns: matched by id or content, else side by side, header or not. */
const pairCells = (a: DocNode[], b: DocNode[]) =>
  pairAlong(
    a,
    b,
    (x, y) => {
      if (x.attrs?.id && x.attrs.id === y.attrs?.id) return 3
      return JSON.stringify(x.content) === JSON.stringify(y.content) ? 2 : 0
    },
    (gone, came) => Array.from({ length: Math.max(gone.length, came.length) }, (_, i): Pair => [gone[i] ?? null, came[i] ?? null]),
  )

/** What changed about a block itself, in words. */
function settingsNote(older: DocNode, newer: DocNode): string {
  const changed = (key: string) => older.attrs?.[key] !== newer.attrs?.[key]
  if (newer.type === 'taskItem' && changed('checked')) return newer.attrs?.checked ? 'Ticked' : 'Unticked'
  if (newer.type === 'heading' && changed('level')) return `Heading level ${String(older.attrs?.level)} to ${String(newer.attrs?.level)}`
  if (newer.type === 'codeBlock') return 'Code language changed'
  if (newer.type === 'callout') return 'Callout type changed'
  if (newer.type === 'orderedList') return 'Numbering changed'
  return 'Settings changed'
}

const FORMATS: Record<string, [added: string, removed: string]> = {
  bold: ['Made bold', 'Bold removed'],
  italic: ['Made italic', 'Italic removed'],
  strike: ['Struck through', 'Strikethrough removed'],
  highlight: ['Highlighted', 'Highlight removed'],
  code: ['Marked as code', 'Code style removed'],
  link: ['Link added', 'Link removed'],
}

/** A change of marks, in words: "Made bold, link removed". */
function formatNote(older: DocMark[] = [], newer: DocMark[] = []): string {
  const parts: string[] = []
  const find = (marks: DocMark[], type: string) => marks.find((m) => m.type === type)
  for (const type of new Set([...older, ...newer].map((m) => m.type))) {
    const [was, now] = [find(older, type), find(newer, type)]
    const words = FORMATS[type] ?? ['Formatting added', 'Formatting removed']
    if (!was) parts.push(words[0])
    else if (!now) parts.push(words[1])
    else if (marksKey([was]) !== marksKey([now])) {
      if (type !== 'link') parts.push('Formatting changed')
      else if (was.attrs?.href === now.attrs?.href) parts.push('Link changed')
      else parts.push(`Link changed from ${String(was.attrs?.href)} to ${String(now.attrs?.href)}`)
    }
  }
  return parts.map((p, i) => (i ? p[0].toLowerCase() + p.slice(1) : p)).join(', ') || 'Formatting changed'
}

/** A word, a run of space, a sign, or an inline node (a chip, a line break). */
type Token = { key: string; text?: string; node?: DocNode; marks?: DocMark[] }

function tokens(content: DocNode[] = []): Token[] {
  return content.flatMap((n): Token[] => {
    if (n.type !== 'text') {
      const target = n.attrs?.pageId ?? n.attrs?.issueId ?? ''
      return [{ key: `${n.type}:${String(target)}:${String(n.attrs?.blockId ?? '')}`, node: n, marks: n.marks }]
    }
    return Array.from(WORDS.segment(n.text ?? ''), ({ segment: text }) => ({ key: `t:${text}`, text, marks: n.marks }))
  })
}

export type Segment = { kind: 'same' | 'added' | 'removed' | 'formatted'; token: Token; note?: string }

/** The two token runs as one: in each changed run what was removed comes first. */
export function diffTokens(older: DocNode[] | undefined, newer: DocNode[] | undefined): Segment[] {
  const a = tokens(older)
  const b = tokens(newer)
  const steps = align(a, b, (x, y) => (x.key === y.key ? 1 : 0), [(x) => x.key])
  const out: Segment[] = []
  let gone: Segment[] = []
  let came: Segment[] = []
  const flush = () => {
    out.push(...gone, ...came)
    gone = []
    came = []
  }
  steps.forEach((s, i) => {
    const x = s.a === undefined ? undefined : a[s.a]
    const y = s.b === undefined ? undefined : b[s.b]
    if (x && y) {
      // A lone space between two changes belongs to both, so a rewritten phrase reads as one change.
      const next = steps[i + 1]
      const between = (gone.length || came.length) && next && (next.a === undefined || next.b === undefined)
      if (between && /^\s+$/.test(y.text ?? '')) {
        gone.push({ kind: 'removed', token: x })
        came.push({ kind: 'added', token: y })
        return
      }
      flush()
      out.push(marksKey(x.marks) === marksKey(y.marks) ? { kind: 'same', token: y } : { kind: 'formatted', token: y, note: formatNote(x.marks, y.marks) })
    } else if (x) gone.push({ kind: 'removed', token: x })
    else came.push({ kind: 'added', token: y! })
  })
  flush()
  return out
}

/** A block's merged text, and the ranges that changed, as offsets in the editor. */
function mergeText(older: DocNode, newer: DocNode, path: number[], marks: DiffMark[]): DocNode[] {
  const content: DocNode[] = []
  let offset = 0
  let last: Extract<DiffMark, { from?: number }> | undefined
  for (const s of diffTokens(older.content, newer.content)) {
    const length = s.token.text?.length ?? 1
    if (s.token.text !== undefined) {
      const tail = content[content.length - 1]
      if (tail?.type === 'text' && marksKey(tail.marks) === marksKey(s.token.marks)) tail.text += s.token.text
      else content.push({ type: 'text', text: s.token.text, ...(s.token.marks ? { marks: s.token.marks } : {}) })
    } else content.push(s.token.node!)
    if (s.kind === 'same') last = undefined
    else if (last && last.kind === s.kind && last.to === offset && (last.kind !== 'formatted' || last.note === s.note)) last.to = offset + length
    else {
      const mark: DiffMark =
        s.kind === 'formatted' ? { kind: 'formatted', path, from: offset, to: offset + length, note: s.note! } : { kind: s.kind, path, from: offset, to: offset + length }
      marks.push(mark)
      last = mark as Extract<DiffMark, { from?: number }>
    }
    offset += length
  }
  return content
}

/** One merged list from two sides' pairs. */
function mergePairs(pairs: Pair[], path: number[], marks: DiffMark[]): DocNode[] {
  const out: DocNode[] = []
  const whole = (kind: 'added' | 'removed', node: DocNode) => {
    marks.push({ kind, path: [...path, out.length] })
    out.push(node)
  }
  for (const [older, newer] of pairs) {
    if (!older) whole('added', newer!)
    else if (!newer) whole('removed', older)
    else if (signature(older) === signature(newer)) out.push(newer)
    else if (ATOMS.has(newer.type)) {
      whole('removed', older)
      whole('added', newer)
    } else {
      const inner: DiffMark[] = []
      const merged = mergeBlock(older, newer, [...path, out.length], inner)
      // Rows and columns that both changed can leave rows of unequal width: such a table is shown old, then new.
      if (newer.type === 'table' && new Set(merged.content?.map((row) => row.content?.length)).size > 1) {
        whole('removed', older)
        whole('added', newer)
      } else {
        for (const mark of inner) marks.push(mark)
        out.push(merged)
      }
    }
  }
  return out
}

const mergeBlocks = (a: DocNode[], b: DocNode[], path: number[], marks: DiffMark[]) => mergePairs(pairBlocks(a, b), path, marks)

/** One block both sides have, compared inside. */
function mergeBlock(older: DocNode, newer: DocNode, path: number[], marks: DiffMark[]): DocNode {
  if (attrsKey(older) !== attrsKey(newer)) marks.push({ kind: 'changed', path, note: settingsNote(older, newer) })
  if (TEXT_BLOCKS.has(newer.type)) return { ...newer, content: mergeText(older, newer, path, marks) }
  const [was, now] = [older.content ?? [], newer.content ?? []]
  if (newer.type === 'tableRow') return { ...newer, content: mergePairs(pairCells(was, now), path, marks) }
  // A toggle has exactly one summary, first: it is compared with the other side's, never added beside it.
  if (newer.type === 'toggle' && was[0] && now[0]) {
    const summary = signature(was[0]) === signature(now[0]) ? now[0] : mergeBlock(was[0], now[0], [...path, 0], marks)
    const body: DiffMark[] = []
    const rest = mergeBlocks(was.slice(1), now.slice(1), path, body)
    // The body's own indices start after the summary. Marks of one block share its path: copy, never edit.
    marks.push(...body.map((m) => ({ ...m, path: m.path.map((index, depth) => (depth === path.length ? index + 1 : index)) })))
    return { ...newer, content: [summary, ...rest] }
  }
  return { ...newer, content: mergeBlocks(was, now, path, marks) }
}

export function diffDocs(older: Doc, newer: Doc): DocDiff {
  const marks: DiffMark[] = []
  const content = mergeBlocks(normalize(older), normalize(newer), [], marks)
  return { content, marks }
}

export type Counts = Record<ChangeKind, number>

export function countChanges(marks: { kind: ChangeKind }[]): Counts {
  const counts: Counts = { added: 0, removed: 0, formatted: 0, changed: 0 }
  for (const m of marks) counts[m.kind]++
  return counts
}
