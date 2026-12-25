import type { ReactElement } from 'react'
import type { Priority } from '../../../data/client'
import type { IssueRow, ProjectRow } from '../../../data/issues'
import { useIssues } from '../../../data/issuesHooks'
import { useKbContext } from '../../../data/kbContext'
import { FilterPicker } from '../../../ui/FilterPicker'
import { assigneeOptions, issueLabels, labelOptions, priorityOptions } from '../attributes'
import { saveAssignee, savePriority, toggleLabel } from '../attributeSaves'
import type { RowAttribute } from './useRowPicker'

/** The picker of the row's assignee, labels or priority, beside its line (`anchor`); `which` is null while closed. */
export function RowPicker({ rowId, which, issue, project, onClose, anchor }: {
  rowId: string
  which: RowAttribute | null
  issue: IssueRow
  project: ProjectRow
  onClose: () => void
  anchor: ReactElement
}) {
  const { orgId } = useKbContext()
  const issues = useIssues()
  const choose = (value: string) => {
    if (which === 'assignee' && value !== (issue.assigneeId ?? '')) saveAssignee(issues, orgId, issue, project, value)
    else if (which === 'labels') toggleLabel(issues, orgId, issue, project, value)
    else if (which === 'priority' && value !== issue.priority) savePriority(issues, orgId, issue, value as Priority)
  }
  const spec =
    which === 'assignee'
      ? { label: 'Assignee', testId: 'assignee-picker', placeholder: 'Filter people', options: assigneeOptions(project), selected: [issue.assigneeId ?? ''], multiple: false }
      : which === 'labels'
        ? { label: 'Labels', testId: 'labels-picker', placeholder: 'Filter labels', options: labelOptions(project), selected: issueLabels(issue, project).map((l) => l.id), multiple: true }
        : { label: 'Priority', testId: 'priority-picker', placeholder: 'Filter priorities', options: priorityOptions(), selected: [issue.priority], multiple: false }
  return (
    <FilterPicker
      {...spec}
      open={!!which}
      onOpenChange={(o) => {
        if (!o) onClose()
      }}
      onChoose={choose}
      align="end"
      returnFocus={() =>
        document.querySelector<HTMLElement>(`[data-picker-row="${rowId}"] a[data-issue-opener]`) ??
        // Removing this group's label can leave only another copy of the issue.
        document.querySelector<HTMLElement>(`[data-issue-id="${issue.id}"] a[data-issue-opener]`)
      }
      anchor={anchor}
    />
  )
}
