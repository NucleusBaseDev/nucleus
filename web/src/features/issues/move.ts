import type { Priority } from '../../data/client'
import type { IssueRow, IssuesData, ProjectRow } from '../../data/issues'
import type { GroupField, ListGroup } from '../../data/issueView'
import { announce } from '../../ui/announce'
import { changeStatus } from './status'

/**
 * Moving a card from one board column to another writes the grouped
 * attribute (FR-46, FR-47): status, type, priority or assignee ('' is
 * Unassigned). Grouped by label, the card's label `from` is replaced by `to`
 * and its other labels stay; No label ('') removes `from`, and from No label
 * `to` is added (owner, 2026-12-11). The change is optimistic; a refusal
 * snaps it back (data layer). Returns false when there is nothing to write.
 */
export function moveIssue(issues: IssuesData, orgId: string, issue: IssueRow, project: ProjectRow, field: GroupField, from: string, to: ListGroup): boolean {
  if (from === to.value) return false
  const key = issue.key ?? issue.title
  switch (field) {
    case 'status': {
      if (!to.status || issue.statusId === to.status.id) return false
      changeStatus(issues, orgId, issue, project, to.status)
      break
    }
    case 'type':
      if (issue.typeId === to.value) return false
      issues.setType(orgId, issue.id, to.value)
      break
    case 'priority':
      if (issue.priority === to.value) return false
      issues.setPriority(orgId, issue.id, to.value as Priority)
      break
    case 'assignee':
      if ((issue.assigneeId ?? '') === to.value) return false
      issues.setAssignee(orgId, issue.id, to.value)
      break
    case 'label': {
      const has = issue.labelIds ?? []
      const add = to.value && !has.includes(to.value) ? [to.value] : []
      const remove = from && has.includes(from) ? [from] : []
      if (!add.length && !remove.length) return false
      issues.changeLabels(orgId, issue.id, add, remove)
      break
    }
    default:
      return false
  }
  announce(`Moved ${key} to ${to.name}`)
  return true
}
