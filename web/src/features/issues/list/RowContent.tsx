import { PRIORITY_NAME } from '../../../data/client'
import type { NestedRow } from '../../../data/issueNesting'
import type { ProjectRow } from '../../../data/issues'
import { useIssues } from '../../../data/issuesHooks'
import { useKbContext } from '../../../data/kbContext'
import { PriorityIcon } from '../../../ui/PriorityIcon'
import { assigneeDeactivated, assigneeName } from '../../../data/issuePeople'
import { isDone, issueLabels } from '../attributes'
import { Avatar, LabelChip } from '../IssueAtoms'
import { DueText } from '../../../ui/DueText'
import { HiddenCount, ParentHint } from '../RowNesting'
import { IssueKey } from '../../../ui/IssueKey'
import srOnly from '../../../ui/srOnly.module.css'
import styles from './RowContent.module.css'

/** What a list row says: key, parent and title, then the labels, type, due date, priority and assignee. */
export function RowContent({ row, project, late }: { row: NestedRow; project: ProjectRow; late: boolean }) {
  const { orgId } = useKbContext()
  const issues = useIssues()
  const { issue, hidden } = row
  const parentKey = issue.parentId ? issues.parentKey(orgId, issue) : undefined
  const assignee = assigneeName(issue, project)
  const labels = issueLabels(issue, project)
  const type = project.types?.find((t) => t.id === issue.typeId)
  return (
    <>
      <IssueKey issueKey={issue.key} prefix={project.keyPrefix} className={styles.key} testId="row-key" />
      {parentKey && <ParentHint parentKey={parentKey} nested={row.depth > 0} />}
      <span className={styles.title} data-testid="row-title">{issue.title}</span>
      {hidden && <HiddenCount done={hidden.filter((r) => isDone(r.issue, project)).length} all={hidden.length} />}
      {issue.pending && (
        <span className={styles.saving} aria-hidden="true">
          Saving<i />
        </span>
      )}
      {labels.length > 0 && (
        <span className={styles.labels}>
          {labels.map((l) => (
            <LabelChip key={l.id} label={l} />
          ))}
        </span>
      )}
      {type && <span className={styles.issueType}>{type.name}</span>}
      {issue.dueDate && (
        <span className={styles.due}>
          <span className={srOnly.srOnly}>Due </span>
          <DueText date={issue.dueDate} late={late} />
        </span>
      )}
      {/* The slots stay for No priority and no assignee, so the columns line up. */}
      <span className={styles.priority}>
        {issue.priority !== 'none' && <PriorityIcon priority={issue.priority} label={`Priority: ${PRIORITY_NAME[issue.priority]}`} />}
      </span>
      <span className={styles.assignee}>
        {assignee && (
          <>
            <Avatar name={assignee} userId={issue.assigneeId ?? ''} deactivated={assigneeDeactivated(issue, project)} />
            <span className={srOnly.srOnly}>Assigned to {assignee}</span>
          </>
        )}
      </span>
    </>
  )
}
