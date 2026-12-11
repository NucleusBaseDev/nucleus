// Sub-issues read from a project's cached rows (FR-42, BEN-43): a row's
// parentId names its parent, so creates and parent changes show at once.

import type { IssueBriefJSON } from '../../data/client'
import type { IssueRow } from '../../data/issues'

type Row = Pick<IssueRow, 'id' | 'number' | 'parentId' | 'failed'>

/** The issue's sub-issues among rows, by number (unconfirmed creates last); refused creates left out. */
export function subIssuesOf<T extends Row>(rows: T[], issueId: string): T[] {
  const order = (r: T) => (r.number === 0 ? Number.MAX_SAFE_INTEGER : r.number)
  return rows.filter((r) => r.parentId === issueId && !r.failed).sort((a, b) => order(a) - order(b))
}

/** A sub-issue as the issue view lists it: from a cached row, else from the server's read. */
export type SubIssueRow = Pick<IssueRow, 'id' | 'title' | 'statusId' | 'number'> & { key: string | null }

const keyNumber = (key: string) => Number(key.slice(key.lastIndexOf('-') + 1)) || 0

/**
 * The issue's sub-issues: the server's list (complete, whatever the project
 * list has loaded) with this tab's changes on top. A cached row wins over the
 * server's entry; one moved away here is left out; one created or moved here
 * is added. By number, unconfirmed creates last.
 */
export function mergeSubIssues(server: IssueBriefJSON[], rows: IssueRow[], issueId: string, cached: (id: string) => IssueRow | undefined): SubIssueRow[] {
  const out = new Map<string, SubIssueRow>()
  for (const s of server) {
    const r = cached(s.id)
    if (!r) out.set(s.id, { id: s.id, key: s.key, title: s.title, statusId: s.statusId, number: keyNumber(s.key) })
    else if (r.parentId === issueId && !r.failed) out.set(r.id, r)
  }
  for (const r of rows) if (r.parentId === issueId && !r.failed && !out.has(r.id)) out.set(r.id, r)
  const order = (r: SubIssueRow) => (r.number === 0 ? Number.MAX_SAFE_INTEGER : r.number)
  return [...out.values()].sort((a, b) => order(a) - order(b))
}

/** The ids of the issue's sub-issues at every depth (a loop in the data stops the walk). */
export function descendantIds(rows: Row[], issueId: string): Set<string> {
  const children = new Map<string, string[]>()
  for (const r of rows) {
    if (!r.parentId) continue
    const list = children.get(r.parentId) ?? []
    list.push(r.id)
    children.set(r.parentId, list)
  }
  const out = new Set<string>()
  const stack = [...(children.get(issueId) ?? [])]
  while (stack.length) {
    const id = stack.pop()!
    if (out.has(id) || id === issueId) continue
    out.add(id)
    stack.push(...(children.get(id) ?? []))
  }
  return out
}

/** The issues a parent picker offers: not the issue itself and none below it (FR-42: no cycles). */
export function parentChoices<T extends Row>(rows: T[], issueId: string): T[] {
  const below = descendantIds(rows, issueId)
  return rows.filter((r) => r.id !== issueId && !below.has(r.id) && !r.failed && r.number > 0)
}

/** Keys walked to reach an issue from its parent (route state), newest last. */
export type IssueTrail = string[]

declare module '@tanstack/react-router' {
  interface HistoryState {
    /** The issues opened on the way to this one, from their Sub-issues: Back returns to the last (FEN-64). */
    issueTrail?: IssueTrail
  }
}
