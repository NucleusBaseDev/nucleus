// Putting issues back: restoring the ones moved to the trash, and finding the
// place in the order by hand that an issue had.

import type { QueryClient } from '@tanstack/react-query'
import type { IssueCache } from './issueCache'
import type { Neighbours } from './issueFields'
import { issuesKeys, type IssueRow } from './issueRows'
import type { OutboxEntry } from './outbox'
import type { CommandQueue } from './queue'

/** history.RestoreWorkspaceItem: it names the exact deletion, so a later one is never restored by mistake. */
export type RestoreP = { orgId: string; workspaceId: string; itemKind: 'issue'; itemId: string; trashUnitId: string }

type Deps = { qc: QueryClient; queue: CommandQueue; cache: IssueCache }

/** The restored issues (meta.restores) show again at once, from the rows this tab still has. */
export function registerIssueRestore({ qc, queue, cache }: Deps) {
  const takeBack = (e: OutboxEntry) => {
    const { projectId, ids } = e.meta?.restores ?? { projectId: '', ids: [] }
    cache.patchList(e.orgId, projectId, (list) => list.filter((id) => !ids.includes(id)))
    for (const id of ids) cache.settled(e.orgId, projectId, id, true)
  }
  queue.register('history.RestoreWorkspaceItem', {
    apply: (e) => {
      const { projectId, ids } = e.meta?.restores ?? { projectId: '', ids: [] }
      const rows = ids.map((id) => cache.issue(e.orgId, id)).filter((r) => !!r)
      for (const row of rows) {
        // For the counts, an issue that comes back is like a new one.
        cache.changes.open(row.id, projectId, undefined)
        cache.changes.saw(row)
      }
      cache.patchList(e.orgId, projectId, (list) => [...rows.map((r) => r.id).filter((id) => !list.includes(id)), ...list])
      return undefined
    },
    acked: (e) => {
      const { projectId, ids } = e.meta?.restores ?? { projectId: '', ids: [] }
      for (const id of ids) cache.settled(e.orgId, projectId, id)
      void qc.invalidateQueries({ queryKey: ['issues', e.orgId, 'issueList', projectId] })
      void qc.invalidateQueries({ queryKey: ['issues', e.orgId, 'issueKey'] })
      for (const area of ['today', 'links', 'trash', 'search']) void qc.invalidateQueries({ queryKey: [area, e.orgId] })
    },
    rejected: (e) => {
      takeBack(e)
      queue.dropFollowing(e)
    },
    discarded: takeBack,
  })
}

/**
 * The issues directly above and below `rank` in the project's order by hand, leaving out the issue itself.
 * One in the trash still marks its place. Undefined when this tab knows neither.
 */
export function placeAt(qc: QueryClient, orgId: string, issue: IssueRow, rank: string): Neighbours | undefined {
  const at = { rank, number: issue.number }
  // At equal ranks the newest comes first, as the server sorts them.
  const isBefore = (a: { rank?: string; number: number }, b: { rank?: string; number: number }) =>
    (a.rank ?? '') < (b.rank ?? '') || (a.rank === b.rank && a.number > b.number)
  let after: IssueRow | undefined
  let before: IssueRow | undefined
  for (const [, row] of qc.getQueriesData<IssueRow>({ queryKey: issuesKeys.issueRow(orgId, '').slice(0, 3) })) {
    if (!row?.rank || row.id === issue.id || row.projectId !== issue.projectId || !row.key || row.pending || row.failed) continue
    if (isBefore(row, at)) {
      if (!after || isBefore(after, row)) after = row
    } else if (!before || isBefore(row, before)) before = row
  }
  return after || before ? { ...(after ? { after: after.id } : {}), ...(before ? { before: before.id } : {}) } : undefined
}
