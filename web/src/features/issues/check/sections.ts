import { emptyComment } from '../../../data/comments'
import type { LinkHeading } from '../../../editor/links'
import { SCHEMA_VERSION, type DocNode } from '../../../editor/schema/model'

// The order in which a description is read on the check screen: its Outcome and
// Acceptance criteria first. It only sorts the top-level blocks; each of them is
// in one part, and none is changed.

/** A section under its heading. */
export type Section = { title: string; heading?: LinkHeading; blocks: DocNode[] }

/** A section that the phone folds under its title; without a title, blocks that no heading names. */
export type Fold = Section & { id: string }

export type Arranged = {
  outcome?: Section
  criteria?: Section
  /** Everything else, as written. */
  rest: DocNode[]
}

const text = (n: DocNode): string => n.text ?? (n.content ?? []).map(text).join('')
const onlyText = (n: DocNode) => (n.content ?? []).every((c) => c.type === 'text')
const level = (n: DocNode) => Number(n.attrs?.level ?? 1)
/** A heading block as others find it: by its id. */
const asHeading = (n: DocNode): LinkHeading | undefined => (n.attrs?.id ? { id: String(n.attrs.id), level: level(n), text: text(n).trim() } : undefined)
const written = (blocks: DocNode[]) => !emptyComment({ schemaVersion: SCHEMA_VERSION, content: blocks })

type Range = { start: number; end: number }
const within = (i: number, r: Range | undefined) => !!r && i >= r.start && i < r.end

/** The sections with this name: each from its heading to the next one that is not below it. */
function named(blocks: DocNode[], name: string): Range[] {
  return blocks.flatMap((b, start) => {
    if (b.type !== 'heading' || !onlyText(b) || text(b).trim().toLowerCase() !== name) return []
    const next = blocks.findIndex((n, i) => i > start && n.type === 'heading' && level(n) <= level(b))
    return [{ start, end: next < 0 ? blocks.length : next }]
  })
}

/**
 * Sorts a description's blocks. Of several sections with the same name the
 * first with something in it counts; the others stay in the rest, and so does
 * an empty one. Where one of the two is written below the other, each has its own
 * blocks.
 */
export function arrange(blocks: DocNode[]): Arranged {
  const own = (r: Range, inner: Range[]) =>
    blocks.filter((_, i) => i > r.start && i < r.end && !inner.some((n) => n.start > r.start && within(i, n)))
  const outcomes = named(blocks, 'outcome')
  const criteria = named(blocks, 'acceptance criteria').find((r) => written(own(r, outcomes)))
  const outcome = outcomes.find((r) => written(own(r, criteria ? [criteria] : [])))
  const section = (r: Range | undefined, other: Range | undefined): Section | undefined =>
    r && { title: text(blocks[r.start]).trim(), heading: asHeading(blocks[r.start]), blocks: own(r, other ? [other] : []) }
  return {
    outcome: section(outcome, criteria),
    criteria: section(criteria, outcome),
    rest: blocks.filter((_, i) => !within(i, outcome) && !within(i, criteria)),
  }
}

/** The sections of the rest, as the phone folds them: a heading below another one stays inside it. */
export function folds(rest: DocNode[]): Fold[] {
  const out: Fold[] = []
  let under = Infinity
  for (const b of rest) {
    const title = b.type === 'heading' ? text(b).trim() : ''
    if (title && level(b) <= under) {
      under = level(b)
      // A chip in the heading has no place in the title, so the heading stays with its text.
      out.push({ id: String(b.attrs?.id ?? out.length), title, heading: asHeading(b), blocks: onlyText(b) ? [] : [b] })
    } else {
      if (!out.length) out.push({ id: 'start', title: '', blocks: [] })
      out[out.length - 1].blocks.push(b)
    }
  }
  return out
}

/** The criteria that are done, and how many there are. A list to choose from holds none. */
export function countCriteria(blocks: DocNode[]): { done: number; total: number } {
  const all = { done: 0, total: 0 }
  const walk = (nodes: DocNode[], choice: boolean) => {
    for (const n of nodes) {
      if (n.type === 'taskItem' && !choice) {
        all.total++
        if (n.attrs?.checked) all.done++
      }
      walk(n.content ?? [], n.type === 'taskList' ? !!n.attrs?.choice : choice)
    }
  }
  walk(blocks, false)
  return all
}

/** What the panel says is missing, if anything. */
export function missingWords({ outcome, criteria, rest }: Arranged): string | undefined {
  const what = !outcome && !criteria ? 'This issue has no Outcome and no acceptance criteria.'
    : !outcome ? 'This issue has no Outcome.'
      : !criteria ? 'This issue has no acceptance criteria.' : undefined
  return what && (written(rest) ? `${what} The full description is below.` : what)
}
