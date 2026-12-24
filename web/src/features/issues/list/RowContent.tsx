import { PRIORITY_NAME } from '../../../data/client'
import type { NestedRow } from '../../../data/issueNesting'
import type { ProjectRow } from '../../../data/issues'
import { useIssues } from '../../../data/issuesHooks'
import { useKbContext } from '../../../data/kbContext'
import { PriorityIcon } from '../../../ui/PriorityIcon'
import { assigneeName, isDone, issueLabels } from '../attributes'
import { Avatar, DueText, LabelChip } from '../IssueAtoms'
import { HiddenCount, ParentHint } from '../RowNesting'

/** What a list row says: key, parent and title, then the labels, type, due date, priority and assignee. */
export function RowContent({ row, project, late }: { row: NestedRow; project: ProjectRow; late: boolean }) {
  const { orgId } = useKbContext()
  const issues = useIssues()
  const { issue, hidden } = row
  const parentKey = issue.parentId ? issues.parentKey(orgId, issue) : undefined
  const assignee = assigneeName(issue, project)
  const labels = issueLabels(issue, project)
  const type = project.types?.find((t) => t.id === issue.typeId)
  const key = issue.key ? (
    <span className="issue-key">{issue.key}</span>
  ) : (
    <span className="issue-key issue-key-pending" aria-label="saving">
      {project.keyPrefix}-…
    </span>
  )
  return (
    <>
      {key}
      {parentKey && <ParentHint parentKey={parentKey} nested={row.depth > 0} />}
      <span className="issue-title">{issue.title}</span>
      {hidden && <HiddenCount done={hidden.filter((r) => isDone(r.issue, project)).length} all={hidden.length} />}
      {issue.pending && (
        <span className="issue-saving" aria-hidden="true">
          Saving<i />
        </span>
      )}
      {labels.length > 0 && (
        <span className="issue-labels">
          {labels.map((l) => (
            <LabelChip key={l.id} label={l} />
          ))}
        </span>
      )}
      {type && <span className="issue-type">{type.name}</span>}
      {issue.dueDate && (
        <span className="issue-due">
          <span className="sr-only">Due </span>
          <DueText date={issue.dueDate} late={late} />
        </span>
      )}
      {/* The slots stay for No priority and no assignee, so the columns line up. */}
      <span className="issue-priority">
        {issue.priority !== 'none' && <PriorityIcon priority={issue.priority} label={`Priority: ${PRIORITY_NAME[issue.priority]}`} />}
      </span>
      <span className="issue-assignee">
        {assignee && (
          <>
            <Avatar name={assignee} userId={issue.assigneeId ?? ''} />
            <span className="sr-only">Assigned to {assignee}</span>
          </>
        )}
      </span>
    </>
  )
}
