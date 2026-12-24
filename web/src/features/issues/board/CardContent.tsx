import { PRIORITY_NAME } from '../../../data/client'
import type { IssueRow, ProjectRow } from '../../../data/issues'
import { useIssues } from '../../../data/issuesHooks'
import { useKbContext } from '../../../data/kbContext'
import { PriorityIcon } from '../../../ui/PriorityIcon'
import { assigneeName, issueLabels } from '../attributes'
import { Avatar, DueText, LabelChip } from '../IssueAtoms'

/** What a card says: key, parent and priority, then the title, labels, assignee and due date. */
export function CardContent({ issue, project, late }: { issue: IssueRow; project: ProjectRow; late: boolean }) {
  const { orgId } = useKbContext()
  const issues = useIssues()
  const assignee = assigneeName(issue, project)
  const labels = issueLabels(issue, project)
  const parentKey = issues.parentKey(orgId, issue)
  const key = issue.key ?? `${project.keyPrefix}-…`
  return (
    <>
      <span className="board-card-top">
        <span className={issue.key ? 'issue-key' : 'issue-key issue-key-pending'} aria-label={issue.key ? undefined : 'saving'}>{key}</span>
        {parentKey && <span className="board-card-parent"><span aria-hidden="true">↳ </span><span className="sr-only">sub-issue of </span>{parentKey}</span>}
        <span className="board-card-priority">
          {issue.priority !== 'none' && <PriorityIcon priority={issue.priority} label={`Priority: ${PRIORITY_NAME[issue.priority]}`} />}
        </span>
      </span>
      <span className="board-card-title">{issue.title}</span>
      {labels.length > 0 && (
        <span className="board-card-labels">
          {labels.map((l) => <LabelChip key={l.id} label={l} />)}
        </span>
      )}
      {(assignee || issue.dueDate) && (
        <span className="board-card-foot">
          {assignee && (
            <>
              <Avatar name={assignee} userId={issue.assigneeId ?? ''} />
              <span className="sr-only">Assigned to {assignee}</span>
            </>
          )}
          {issue.dueDate && (
            <span className="board-card-due">
              <span className="sr-only">Due </span>
              <DueText date={issue.dueDate} late={late} />
            </span>
          )}
        </span>
      )}
    </>
  )
}
