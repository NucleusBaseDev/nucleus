import { useSyncExternalStore } from 'react'
import type { StatusJSON } from '../../data/client'
import type { IssueRow, IssuesData, ProjectRow } from '../../data/issues'
import { announce } from '../../ui/announce'

// Issues celebrating a move into a done-category status (EXPERIENCE
// Completion): the status icon pulses for ~600 ms, then settles to the
// glowing done tick. Under reduce motion the CSS shows the settled state.
const celebrating = new Set<string>()
const listeners = new Set<() => void>()
let version = 0
const CELEBRATION_MS = 700

function changed() {
  version++
  for (const l of listeners) l()
}

function celebrate(issueId: string) {
  celebrating.add(issueId)
  changed()
  setTimeout(() => {
    celebrating.delete(issueId)
    changed()
  }, CELEBRATION_MS)
}

export function useCelebrating(issueId: string) {
  useSyncExternalStore(
    (fn) => {
      listeners.add(fn)
      return () => listeners.delete(fn)
    },
    () => version,
  )
  return celebrating.has(issueId)
}

/** Changes an issue's status (optimistic), celebrating a move into done and announcing the new status. */
export function changeStatus(issues: IssuesData, orgId: string, issue: IssueRow, project: ProjectRow | undefined, to: StatusJSON) {
  if (issue.statusId === to.id) return
  const from = project?.statuses?.find((s) => s.id === issue.statusId)
  issues.setStatus(orgId, issue.id, to.id)
  if (to.category === 'done' && from?.category !== 'done') celebrate(issue.id)
  announce(to.name)
}
