import { useNavigate, useRouterState } from '@tanstack/react-router'
import { useMemo } from 'react'
import type { IssueRow, ProjectRow } from '../../../data/issues'
import { viewFromSearch } from '../../../data/issueView'
import { useIssueList, useIssues } from '../../../data/issuesHooks'
import { listMode, rememberedView, setReturnFocus } from '../route'

/**
 * Where the issue's neighbours and Back lead. The view the issue was opened
 * from (route state), else the project's remembered one: Back returns to it
 * and J/K follow its order. `onStep` hears of a step asked for by key.
 */
export function useIssueSteps(orgId: string, issue: IssueRow, project: ProjectRow, onStep: (direction: 1 | -1) => void) {
  const issues = useIssues()
  const navigate = useNavigate()
  const fromView = useRouterState({ select: (s) => s.location.state.listView })
  const backSearch = useMemo(() => fromView ?? rememberedView(orgId, project.id), [fromView, orgId, project.id])
  const viewKeyOf = JSON.stringify(backSearch)
  // eslint-disable-next-line react-hooks/exhaustive-deps
  const view = useMemo(() => viewFromSearch(backSearch), [viewKeyOf])
  const { model, query } = useIssueList(orgId, project.id, view)
  // The issues opened on the way here from their Sub-issues: Back returns one level per press.
  const trail = useRouterState({ select: (s) => s.location.state.issueTrail }) ?? []

  // Only confirmed issues (with a key) are stepped through and counted, in the view's order: as the list or the board shows them.
  const shownOrder = listMode(orgId, project.id) === 'board' ? model?.boardOrder : model?.order
  const order = (shownOrder ?? []).filter((id) => {
    const r = issues.issue(orgId, id)
    return !!r?.key && !r.pending && !r.failed
  })
  const at = query.data && query.data.loaded !== false && !query.data.nextCursor ? order.indexOf(issue.id) : -1

  const go = (delta: 1 | -1, key?: KeyboardEvent) => {
    if (key) onStep(delta)
    const id = order[at + delta]
    if (at < 0 || !id) return
    const next = issues.issue(orgId, id)
    if (next?.key) void navigate({ to: '/o/$orgId/issue/$issueKey', params: { orgId, issueKey: next.key }, ...(fromView ? { state: { listView: fromView } } : {}) })
  }
  const toList = () => {
    void navigate({ to: '/o/$orgId/p/$projectKey', params: { orgId, projectKey: project.keyPrefix }, search: backSearch })
  }
  const back = () => {
    const up = trail[trail.length - 1]
    if (up) {
      void navigate({ to: '/o/$orgId/issue/$issueKey', params: { orgId, issueKey: up }, state: { issueTrail: trail.slice(0, -1), listView: fromView } })
      return
    }
    setReturnFocus(issue.id)
    toList()
  }
  return {
    /** The view stepped through, and its list. */
    view,
    query,
    /** The issue's place among `count` issues; -1 while the list is not complete. */
    at,
    count: order.length,
    trail,
    go,
    back,
    toList,
  }
}
