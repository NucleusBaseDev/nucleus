import type { IssueRow, ProjectRow } from '../../data/issues'
import { assigneeDeactivated, assigneeName } from '../../data/issuePeople'
import type { IssueLineParts } from '../../ui/IssueLine'
import { issueLabels, overdue } from './attributes'

/** What an issue's row shows after its title (ui/IssueLine), read against its project. `today` (YYYY-MM-DD) is the day its due date is written against. */
export function issueParts(issue: IssueRow, project: ProjectRow, today: string): Required<IssueLineParts> {
  const { assigneeId, dueDate } = issue
  return {
    type: project.types?.find((t) => t.id === issue.typeId)?.name ?? '',
    labels: issueLabels(issue, project),
    priority: issue.priority,
    due: dueDate ? { date: dueDate, late: overdue(issue, project, today), today } : null,
    assignee: assigneeId ? { id: assigneeId, name: assigneeName(issue, project), deactivated: assigneeDeactivated(issue, project) } : null,
  }
}
