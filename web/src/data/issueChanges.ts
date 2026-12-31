// What this tab changed that a server count may not include yet. A count of
// issues comes from the server, which knows all of them; these are the
// changes to put on top of it, so that it is right at once.

import type { IssueRow } from './issueRows'

type Change = {
  projectId: string
  /** The row as the server had it; undefined for an issue created here. */
  before: IssueRow | undefined
  /** The row since. It is kept here because the query cache drops rows no screen shows. */
  after: IssueRow | undefined
  /** When the server answered. Undefined while it has not. */
  settledAt?: number
  /** Moved to the trash, or never created after all. */
  gone?: boolean
}

/** One issue as a count included it, and as it is now; undefined where it didn't exist, or doesn't any more. */
export type Uncounted = { before: IssueRow | undefined; after: IssueRow | undefined }

/** How many issues, and changes of one, to remember: more than are made while a count is read. */
const KEPT = 500
const KEPT_PER_ISSUE = 20

export class IssueChanges {
  /** Counts the events; only their order matters. */
  private clock = 0
  private readonly byIssue = new Map<string, Change[]>()

  /** Now. A read takes it before it starts: what settles later may be missing from its answer. */
  mark(): number {
    return ++this.clock
  }

  /** The issue is about to change, or to be created (no `before`). Until that settles, further changes belong to it. */
  open(id: string, projectId: string, before: IssueRow | undefined) {
    const changes = this.byIssue.get(id) ?? []
    if (changes.length && changes[changes.length - 1].settledAt === undefined) return
    // Set again, the issue moves to the end: the map stays in the order of the last change.
    this.byIssue.delete(id)
    this.byIssue.set(id, [...changes.slice(-KEPT_PER_ISSUE), { projectId, before, after: before }])
    this.forget()
  }

  /** The issue's row is now this one. */
  saw(row: IssueRow) {
    const last = this.byIssue.get(row.id)?.at(-1)
    if (last) last.after = row
  }

  /** The server answered the issue's change: a read from now on includes it. Returns what the change was. */
  settle(id: string, gone = false): Uncounted | undefined {
    const last = this.byIssue.get(id)?.at(-1)
    if (!last || last.settledAt !== undefined) return undefined
    last.settledAt = this.mark()
    last.gone = gone
    return { before: last.before, after: gone ? undefined : last.after }
  }

  /** The project's issues that changed since a read started, as that read counted them. */
  since(projectId: string, mark: number): Uncounted[] {
    const out: Uncounted[] = []
    for (const changes of this.byIssue.values()) {
      const last = changes[changes.length - 1]
      const first = changes.find((c) => c.settledAt === undefined || c.settledAt > mark)
      if (first?.projectId === projectId) out.push({ before: first.before, after: last.gone ? undefined : last.after })
    }
    return out
  }

  clear() {
    this.byIssue.clear()
  }

  private forget() {
    for (const [id, changes] of this.byIssue) {
      if (this.byIssue.size <= KEPT) return
      if (changes[changes.length - 1].settledAt !== undefined) this.byIssue.delete(id)
    }
  }
}
