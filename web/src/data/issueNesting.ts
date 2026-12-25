// Sub-issues under their parent in the list (FR-42): one group's issues, in
// view order, with each sub-issue moved under its parent when that is in the
// same group. Nothing is left out: a sub-issue whose parent isn't there
// (filtered out, in another group, on a page not loaded yet) stays a row of
// its own.

import type { IssueRow } from './issueRows'
import type { ListGroup } from './issueView'

export type NestedRow = {
  issue: IssueRow
  /** 0 for a row of its own, 1 under its parent, and so on. */
  depth: number
  /** Per level from 1 to depth: whether another row of that level comes further down. */
  goesOn: boolean[]
  /** How many rows are nested below it, at every depth; they follow it directly. */
  below: number
  /** Those rows, when the row is a closed parent (openRows). */
  hidden?: NestedRow[]
}

/** The group's rows with sub-issues under their parents; the issues of each parent keep the view's order. */
export function nestRows(issues: IssueRow[]): NestedRow[] {
  const here = new Set(issues.map((i) => i.id))
  const children = new Map<string, IssueRow[]>()
  const isTop = (i: IssueRow) => !i.parentId || !here.has(i.parentId)
  for (const i of issues) {
    if (isTop(i)) continue
    const list = children.get(i.parentId!)
    if (list) list.push(i)
    else children.set(i.parentId!, [i])
  }
  const out: NestedRow[] = []
  const seen = new Set<string>()
  const visit = (issue: IssueRow, goesOn: boolean[]) => {
    seen.add(issue.id)
    const row: NestedRow = { issue, depth: goesOn.length, goesOn, below: 0 }
    const at = out.push(row)
    const under = (children.get(issue.id) ?? []).filter((c) => !seen.has(c.id))
    for (const [k, c] of under.entries()) visit(c, [...goesOn, k < under.length - 1])
    row.below = out.length - at
  }
  for (const i of issues) if (isTop(i)) visit(i, [])
  // Two changes that crossed can leave a loop of parents for a moment: its rows still show.
  for (const i of issues) if (!seen.has(i.id)) visit(i, [])
  return out
}

/** The rows left when the sub-issues of closed parents are hidden; each closed parent holds its own. */
export function openRows(rows: NestedRow[], closed: (id: string) => boolean): NestedRow[] {
  const out: NestedRow[] = []
  for (let k = 0; k < rows.length; k++) {
    const row = rows[k]
    if (!row.below || !closed(row.issue.id)) {
      out.push(row)
      continue
    }
    out.push({ ...row, hidden: rows.slice(k + 1, k + 1 + row.below) })
    k += row.below
  }
  return out
}

/** Where a row stands among the rows it moves between by hand: those under the same parent (`under`), or the group's top-level rows. */
export type SiblingPlace = { among: IssueRow[]; at: number; under?: IssueRow }

/** Each row's place among its siblings, by issue id; `rows` is one group's, from nestRows. */
export function siblingPlaces(rows: NestedRow[]): Map<string, SiblingPlace> {
  const out = new Map<string, SiblingPlace>()
  // The siblings read so far at each depth, down to the row at hand.
  const levels: { among: IssueRow[]; under?: IssueRow }[] = []
  for (const { issue, depth } of rows) {
    levels.splice(depth + 1)
    const level = (levels[depth] ??= { among: [], under: levels[depth - 1]?.among.at(-1) })
    out.set(issue.id, { ...level, at: level.among.push(issue) - 1 })
  }
  return out
}

/** The issues the issue is nested under in its group, nearest first. */
export function nestedUnder(issues: IssueRow[], issue: IssueRow): string[] {
  const byId = new Map(issues.map((i) => [i.id, i]))
  const out: string[] = []
  let at = byId.get(issue.parentId ?? '')
  while (at && at.id !== issue.id && !out.includes(at.id)) {
    out.push(at.id)
    at = byId.get(at.parentId ?? '')
  }
  return out
}

/** The list's order of the groups' issues, each issue once: viewOrder with sub-issues under their parents. */
export function nestedOrder(groups: ListGroup[]): string[] {
  return [...new Set(groups.flatMap((g) => nestRows(g.issues).map((r) => r.issue.id)))]
}
