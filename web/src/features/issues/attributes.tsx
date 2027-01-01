import { PRIORITIES, PRIORITY_NAME, type LabelJSON, type Priority } from '../../data/client'
import type { IssueRow, ProjectRow } from '../../data/issues'
import { isOverdue, noonOf } from '../../ui/dates'
import type { FilterOption } from '../../ui/FilterPicker'
import { LabelDot } from '../../ui/LabelDot'
import { PriorityIcon } from '../../ui/PriorityIcon'
import { Avatar } from './IssueAtoms'

// An issue's assignee, labels and due date read against its project (FR-41),
// for the attribute sidebar and the list rows.

/** The assignee's username: from the project's members, else as the server last named them (a member who left). */
export function assigneeName(issue: IssueRow, project: ProjectRow): string {
  if (!issue.assigneeId) return ''
  return project.members?.find((m) => m.userId === issue.assigneeId)?.username ?? issue.assigneeName ?? 'Someone'
}

/** The issue's labels, in the project's order; labels deleted meanwhile are left out. */
export function issueLabels(issue: IssueRow, project: ProjectRow): LabelJSON[] {
  const on = new Set(issue.labelIds ?? [])
  return (project.labels ?? []).filter((l) => on.has(l.id))
}

/** Whether the issue's status is in a done category. */
export function isDone(issue: IssueRow, project: ProjectRow): boolean {
  return project.statuses?.find((s) => s.id === issue.statusId)?.category === 'done'
}

/** The due date is before today (useToday) and the issue is open (DESIGN Overdue). */
export const overdue = (issue: IssueRow, project: ProjectRow, today: string) => isOverdue(issue.dueDate, isDone(issue, project), noonOf(today))

/** The assignee picker's choices: Unassigned, then the members by name. */
export function assigneeOptions(project: ProjectRow): FilterOption[] {
  return [
    { value: '', name: 'Unassigned', icon: <Avatar name="" userId="" /> },
    ...(project.members ?? []).map((m) => ({ value: m.userId, name: m.username, icon: <Avatar name={m.username} userId={m.userId} /> })),
  ]
}

/** The labels picker's choices: the project's labels by name. */
export function labelOptions(project: ProjectRow): FilterOption[] {
  return (project.labels ?? []).map((l) => ({ value: l.id, name: l.name, icon: <LabelDot color={l.color} /> }))
}

/** Priorities as the picker lists them: none first, then highest to lowest. */
const PRIORITY_MENU: Priority[] = ['none', ...PRIORITIES.slice(1).reverse()]

/** The priority picker's choices. */
export function priorityOptions(): FilterOption[] {
  return PRIORITY_MENU.map((p) => ({ value: p, name: PRIORITY_NAME[p], icon: <PriorityIcon priority={p} label={null} /> }))
}
