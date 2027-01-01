import { useNavigate, useRouterState } from '@tanstack/react-router'
import type { IssueRow, ProjectRow } from '../../../data/issues'
import { useIssues } from '../../../data/issuesHooks'
import { useNeedsYou } from '../../../data/todayHooks'
import { showMessage } from '../../../ui/showMessage'
import { useOfferUndo } from '../../undo'
import { useBackToToday } from '../issue/useBackToToday'
import { changeStatus } from '../status'
import { checked } from '../undoOffer'
import { acceptedStatus, waitsForPerson } from './statuses'
import { nextToCheck } from './nextToCheck'

/**
 * Accepts an open issue that waits for a person: it moves to `to`, the project's
 * first done status (none: it can't be accepted), and the next issue that waits
 * for the user opens. After the last one Today opens again if it was opened from
 * there, else the issue stays (`onStay`). The message offers Undo, which also returns to the issue.
 */
export function useAccept(orgId: string, issue: IssueRow, project: ProjectRow, onStay: () => void) {
  const issues = useIssues()
  const navigate = useNavigate()
  const offerUndo = useOfferUndo()
  const needs = useNeedsYou(project.workspaceId)
  const backToToday = useBackToToday(orgId)
  const { listView, fromToday, issueTrail, afterAccept } = useRouterState({ select: (s) => s.location.state })
  const statuses = project.statuses ?? []
  const to = acceptedStatus(statuses)

  const open = (key: string, state: object) => void navigate({ to: '/o/$orgId/issue/$issueKey', params: { orgId, issueKey: key }, state })
  const accept = () => {
    if (!to || !waitsForPerson(statuses.find((s) => s.id === issue.statusId))) return
    const next = nextToCheck(needs?.items ?? [], issue.id)
    const key = issue.key ?? issue.title
    offerUndo(() => changeStatus(issues, orgId, issue, project, to), {
      ...checked(issue, `${key} accepted${next ? '. This is the next one' : ''}`),
      verb: 'Accept',
      staysForNextView: !!next || !!backToToday,
      onUndone: () => { if (next && issue.key) open(issue.key, { listView, fromToday, issueTrail, afterAccept }) },
      onRefused: () => showMessage({ text: `${key} couldn’t be accepted. It still waits.`, urgent: true }),
    })
    // The view of a list belongs to its project.
    if (next) open(next.key!, { fromToday, afterAccept: true, ...(next.projectId === project.id ? { listView } : {}) })
    else if (backToToday) backToToday()
    else onStay()
  }
  return { to, accept }
}
