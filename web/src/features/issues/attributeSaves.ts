import { PRIORITY_NAME, type Priority } from '../../data/client'
import type { IssueRow, IssuesData, ProjectRow } from '../../data/issues'
import { announce } from '../../ui/announce'

// The attribute changes that the issue screen and the list's row pickers both
// make: each is saved (optimistic) and announced. changeStatus in status.ts is
// the one for the status. The caller leaves out a choice that changes nothing.

export function savePriority(issues: IssuesData, orgId: string, issue: IssueRow, priority: Priority) {
  issues.setPriority(orgId, issue.id, priority)
  announce(PRIORITY_NAME[priority])
}

/** '' is Unassigned. */
export function saveAssignee(issues: IssuesData, orgId: string, issue: IssueRow, project: ProjectRow, userId: string) {
  issues.setAssignee(orgId, issue.id, userId)
  announce(userId ? `Assigned to ${project.members?.find((m) => m.userId === userId)?.username ?? ''}` : 'Unassigned')
}

/** Removes the label from an issue that has it, else adds it. */
export function toggleLabel(issues: IssuesData, orgId: string, issue: IssueRow, project: ProjectRow, labelId: string) {
  const on = (issue.labelIds ?? []).includes(labelId)
  issues.changeLabels(orgId, issue.id, on ? [] : [labelId], on ? [labelId] : [])
  const name = project.labels?.find((l) => l.id === labelId)?.name ?? ''
  announce(on ? `Removed ${name}` : `Added ${name}`)
}
