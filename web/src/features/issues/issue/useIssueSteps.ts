import { useNavigate, useRouterState } from '@tanstack/react-router'
import { useMemo } from 'react'
import { isIncomplete, type IssueRow, type ProjectRow } from '../../../data/issues'
import { viewFromSearch } from '../../../data/issueView'
import { useIssueList, useIssuePlace, useIssues } from '../../../data/issuesHooks'
import { useBackToToday } from './useBackToToday'
import { listMode, rememberedView, setReturnFocus } from '../route'

/** Where the issue stands: its place from 1 among `count` issues, 0 when the view leaves it out, and the keys on either side. */
type Place = { position: number; count: number; previous?: string; next?: string }

/**
 * Where the issue's neighbours and Back lead. The view the issue was opened
 * from (route state), else the project's remembered one: Back returns to it
 * and J/K follow its order. From Today, Back returns there. `onStep` hears of a step asked for by key.
 */
export function useIssueSteps(orgId: string, issue: IssueRow, project: ProjectRow, onStep: (direction: 1 | -1) => void) {
  const navigate = useNavigate()
  const fromView = useRouterState({ select: (s) => s.location.state.listView })
  const backSearch = useMemo(() => fromView ?? rememberedView(orgId, project.id), [fromView, orgId, project.id])
  const viewKeyOf = JSON.stringify(backSearch)
  // eslint-disable-next-line react-hooks/exhaustive-deps
  const view = useMemo(() => viewFromSearch(backSearch), [viewKeyOf])
  const fromToday = useRouterState({ select: (s) => s.location.state.fromToday })
  const backToToday = useBackToToday(orgId)
  // The issues opened on the way here from their Sub-issues: Back returns one level per press.
  const trail = useRouterState({ select: (s) => s.location.state.issueTrail }) ?? []
  const { place, status, retry } = usePlace(orgId, issue, project, view)

  const go = (delta: 1 | -1, key?: KeyboardEvent) => {
    if (key) onStep(delta)
    const to = delta > 0 ? place?.next : place?.previous
    if (to) void navigate({ to: '/o/$orgId/issue/$issueKey', params: { orgId, issueKey: to }, ...(fromView || fromToday ? { state: { listView: fromView, fromToday } } : {}) })
  }
  const toList = () => {
    void navigate({ to: '/o/$orgId/p/$projectKey', params: { orgId, projectKey: project.keyPrefix }, search: backSearch })
  }
  const back = () => {
    const up = trail[trail.length - 1]
    if (up) {
      void navigate({ to: '/o/$orgId/issue/$issueKey', params: { orgId, issueKey: up }, state: { issueTrail: trail.slice(0, -1), listView: fromView, fromToday, goesBack: true } })
      return
    }
    if (backToToday) {
      backToToday()
      return
    }
    onLeave()
    toList()
  }
  /** The list takes the focus back to this issue's row. Also for a link to it. */
  const onLeave = () => setReturnFocus(issue.id)
  return { place, status, retry, trail, go, back, toList, listSearch: backSearch, onLeave }
}

/**
 * The issue's place in the view, as the list or the board shows it. This tab's
 * rows say it when they are all loaded, so that a change made here counts at
 * once; else the server does. Only confirmed issues (with a key) count.
 */
function usePlace(orgId: string, issue: IssueRow, project: ProjectRow, view: ReturnType<typeof viewFromSearch>) {
  const issues = useIssues()
  const { model, query, view: shown } = useIssueList(orgId, project.id, view)
  const layout = listMode(orgId, project.id)
  const confirmed = (r: IssueRow | undefined) => !!r?.key && !r.pending && !r.failed
  const loaded = !!model && !!query.data && !isIncomplete(query.data)
  const read = useIssuePlace(orgId, project.id, shown, { issueId: issue.id, layout }, !loaded && confirmed(issue))

  const fromRows = (order: string[]): Place => {
    const ids = order.filter((id) => confirmed(issues.issue(orgId, id)))
    const at = ids.indexOf(issue.id)
    const key = (id: string | undefined) => (id ? issues.issue(orgId, id)?.key ?? undefined : undefined)
    return { position: at + 1, count: ids.length, previous: at > 0 ? key(ids[at - 1]) : undefined, next: key(ids[at + 1]) }
  }
  const fromServer = (): Place | undefined => {
    const { data } = read
    return data && { position: data.position, count: data.total, previous: data.previous?.key, next: data.next?.key }
  }
  const at = !confirmed(issue) ? undefined : loaded ? fromRows(layout === 'board' ? model.boardOrder : model.order) : fromServer()
  return {
    // From outside the view both keys lead to its first issue.
    place: at && !at.position ? { ...at, previous: at.next } : at,
    /** What keeps the place from being known. An issue not saved yet has none. */
    status: at || !confirmed(issue) ? undefined : read.isError ? ('failed' as const) : ('loading' as const),
    retry: () => void read.refetch(),
  }
}
