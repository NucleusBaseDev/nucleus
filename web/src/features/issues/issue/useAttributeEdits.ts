import { useEffect, useState } from 'react'
import type { Priority, StatusJSON } from '../../../data/client'
import type { IssueField, IssueRow, ProjectRow } from '../../../data/issues'
import { useIssues } from '../../../data/issuesHooks'
import { announce } from '../../../ui/announce'
import { formatDate } from '../../../ui/dates'
import { saveAssignee, savePriority, toggleLabel } from '../attributeSaves'
import { changeStatus } from '../status'

export type FieldError = { field: IssueField; message: string }
export type Choose = {
  status: (s: StatusJSON) => void
  type: (typeId: string) => void
  priority: (p: Priority) => void
  assignee: (userId: string) => void
  label: (labelId: string) => void
  due: (date: string) => void
  parent: (parentId: string) => void
}

/** A field as a refusal names it. */
const FIELD_WORD: Record<IssueField, string> = {
  status: 'status', type: 'type', priority: 'priority', title: 'title', assignee: 'assignee', labels: 'labels', dueDate: 'due date', parent: 'parent',
  custom: 'attribute', rank: 'place',
}

/**
 * Changes the issue's attributes: `choose` has one function per picker, which
 * saves and announces the choice. `error` is the server's last refusal, until
 * the next choice.
 */
export function useAttributeEdits(orgId: string, issue: IssueRow, project: ProjectRow, rows: IssueRow[]) {
  const issues = useIssues()
  const [error, setError] = useState<FieldError | null>(null)
  useEffect(
    () =>
      issues.onEvent((e) => {
        // A custom attribute shows its refusal under its own field (CustomAttributes).
        if (e.kind === 'rejected' && !e.create && e.id === issue.id && e.field && e.field !== 'title' && e.field !== 'custom') setError({ field: e.field, message: `Couldn’t change the ${FIELD_WORD[e.field]}. ${e.message}` })
      }),
    [issues, issue.id],
  )
  const choose: Choose = {
    status: (s) => {
      setError(null)
      changeStatus(issues, orgId, issue, project, s)
    },
    type: (typeId) => {
      setError(null)
      issues.setType(orgId, issue.id, typeId)
      announce(project.types?.find((t) => t.id === typeId)?.name ?? '')
    },
    priority: (priority) => {
      if (priority === issue.priority) return
      setError(null)
      savePriority(issues, orgId, issue, priority)
    },
    assignee: (userId) => {
      if (userId === (issue.assigneeId ?? '')) return
      setError(null)
      saveAssignee(issues, orgId, issue, project, userId)
    },
    label: (labelId) => {
      setError(null)
      toggleLabel(issues, orgId, issue, project, labelId)
    },
    due: (date) => {
      setError(null)
      issues.setDueDate(orgId, issue.id, date)
      announce(date ? `Due ${formatDate(date)}` : 'No due date')
    },
    parent: (parentId) => {
      if (parentId === (issue.parentId ?? '')) return
      setError(null)
      issues.setParent(orgId, issue.id, parentId)
      const p = rows.find((r) => r.id === parentId)
      announce(p ? `Parent ${p.key}` : 'No parent')
    },
  }
  return { choose, error }
}
