import { PRIORITY_NAME } from '../../../data/client'
import type { IssueRow, ProjectRow } from '../../../data/issues'
import { useIssues } from '../../../data/issuesHooks'
import { useKbContext } from '../../../data/kbContext'
import { PriorityIcon } from '../../../ui/PriorityIcon'
import { assigneeDeactivated, assigneeName } from '../../../data/issuePeople'
import { issueLabels } from '../attributes'
import { Avatar } from '../../../ui/Avatar'
import { Claim } from '../../../ui/Claim'
import { CriteriaMeter } from '../../../ui/CriteriaMeter'
import { LabelChip } from '../../../ui/LabelChip'
import { DueText } from '../../../ui/DueText'
import { IssueKey } from '../../../ui/IssueKey'
import srOnly from '../../../ui/srOnly.module.css'
import styles from './CardContent.module.css'

/** What a card says: key, parent and priority, then the title, labels, assignee and due date, and the work on it. */
export function CardContent({ issue, project, late }: { issue: IssueRow; project: ProjectRow; late: boolean }) {
  const { orgId } = useKbContext()
  const issues = useIssues()
  const assignee = assigneeName(issue, project)
  const labels = issueLabels(issue, project)
  const parentKey = issues.parentKey(orgId, issue)
  return (
    <>
      <span className={styles.cardTop}>
        <IssueKey issueKey={issue.key} prefix={project.keyPrefix} className={styles.key} />
        {parentKey && <span className={styles.parent}><span aria-hidden="true">↳ </span><span className={srOnly.srOnly}>sub-issue of </span>{parentKey}</span>}
        <span className={styles.priority}>
          {issue.priority !== 'none' && <PriorityIcon priority={issue.priority} label={`Priority: ${PRIORITY_NAME[issue.priority]}`} />}
        </span>
      </span>
      <span className={styles.cardTitle} data-testid="card-title">{issue.title}</span>
      {labels.length > 0 && (
        <span className={styles.labels}>
          {labels.map((l) => <LabelChip key={l.id} label={l} />)}
        </span>
      )}
      {(assignee || issue.dueDate) && (
        <span className={styles.cardFoot}>
          {assignee && (
            <>
              <Avatar name={assignee} userId={issue.assigneeId ?? ''} deactivated={assigneeDeactivated(issue, project)} />
              <span className={srOnly.srOnly}>Assigned to {assignee}</span>
            </>
          )}
          {issue.dueDate && (
            <span className={styles.due}>
              <span className={srOnly.srOnly}>Due </span>
              <DueText date={issue.dueDate} late={late} />
            </span>
          )}
        </span>
      )}
      <WorkLine issue={issue} />
    </>
  )
}

/** One line on who works on the issue, or else how far its criteria are; none when there is nothing to say. */
function WorkLine({ issue: { claim, criteria } }: { issue: IssueRow }) {
  if (!claim && !criteria?.total) return null
  return (
    <span className={styles.work} data-testid="card-work">
      {claim ? <Claim holder={claim.holder} claimedAt={claim.claimedAt} lastWriteAt={claim.lastWriteAt} /> : <CriteriaMeter {...criteria!} />}
    </span>
  )
}
