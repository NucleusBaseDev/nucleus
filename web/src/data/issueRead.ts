// Reading one issue: the issue view's query, and the read after a restore.

import { queryOptions, type QueryClient } from '@tanstack/react-query'
import type { Doc } from '../editor/schema/model'
import type { ChoiceMarks } from './choiceMarks'
import { getIssueByKey, type IssueChoicesJSON, type IssueViewJSON } from './client'
import type { IssueCache } from './issueCache'
import type { IssueDrafts } from './issueDrafts'
import { issuesKeys, type IssueRef } from './issueRows'
import type { CommandQueue } from './queue'
import { retryOnce, storedEditsKnown } from './reads'

type Deps = { qc: QueryClient; queue: CommandQueue; cache: IssueCache; drafts: IssueDrafts; choices: ChoiceMarks<IssueChoicesJSON> }

export class IssueRead {
  private readonly deps: Deps

  constructor(deps: Deps) {
    this.deps = deps
  }

  /** One issue by key, with its description (seeds issueRow, issueDetail and the project). */
  query(orgId: string, key: string) {
    const { queue, cache, drafts } = this.deps
    return queryOptions({
      queryKey: issuesKeys.issueKey(orgId, key),
      queryFn: async ({ signal }): Promise<IssueRef> => {
        await storedEditsKnown(queue)
        const countedAt = cache.changes.mark()
        const v = await getIssueByKey(orgId, key, signal)
        const { description, ...row } = this.row(orgId, v)
        if (v.parent) cache.noteParents([v.parent])
        const live = drafts.takeLiveRead(row.id)
        cache.setProjectOf(orgId, v, countedAt)
        cache.setIssue(orgId, { ...row })
        // Not a description in conflict: re-running it would rebuild its stale notice.
        queue.reapply((e) => e.target === row.id && e.name !== 'issues.UpdateDescription')
        drafts.received(orgId, row.id, { description: description as Doc, contentRevision: row.contentRevision }, live)
        return { id: row.id, projectId: row.projectId, statusId: row.statusId, intoStatus: v.intoStatus, parent: v.parent ?? null, subIssues: v.subIssues ?? [] }
      },
      staleTime: 30_000,
      retry: retryOnce,
    })
  }

  /** Keeps what the read says about the choices beside the issue's row, and returns the rest. */
  private row(orgId: string, { issue: { choicesDone, ...issue } }: IssueViewJSON) {
    this.deps.choices.received(orgId, issue.id, choicesDone, issue.description as Doc)
    return issue
  }

  /** Reads only the issue's fields again: an open description is not touched. */
  async refreshRow(orgId: string, issueId: string, key: string) {
    const { cache } = this.deps
    const { description: _, ...row } = this.row(orgId, await getIssueByKey(orgId, key))
    cache.setIssue(orgId, row)
    cache.reapplyFor(issueId)
  }

  /** Reads the issue again from the server (after a restore): description, counters, title and status. */
  async reload(orgId: string, issueId: string) {
    const { qc, cache, drafts } = this.deps
    const key = cache.issue(orgId, issueId)?.key
    if (!key) {
      // Not in the row cache: every issue read of the org refetches.
      await qc.invalidateQueries({ queryKey: issuesKeys.all(orgId) })
      return
    }
    const v = await getIssueByKey(orgId, key)
    const { description, ...row } = this.row(orgId, v)
    cache.setIssue(orgId, { ...row })
    drafts.replace(orgId, row.id, { description: description as Doc, contentRevision: row.contentRevision })
  }
}
