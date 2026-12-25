import type { StatusJSON } from '../../../data/client'
import type { IssueRow, ProjectRow } from '../../../data/issues'
import { StatusIcon } from '../../../ui/StatusIcon'
import statusStyles from '../../../ui/StatusIcon.module.css'
import { StatusMenu } from '../../../ui/StatusMenu'

/** The row's status: an icon that opens the status menu, or only the icon for who can't edit. */
export function RowStatus({ issue, project, status, canEdit, celebrate, onChoose }: {
  issue: IssueRow
  project: ProjectRow
  status: StatusJSON
  canEdit: boolean
  celebrate: boolean
  onChoose: (s: StatusJSON) => void
}) {
  const icon = <StatusIcon category={status.category} label={null} />
  if (!canEdit) {
    return (
      <span className={statusStyles.button} data-testid="status-readonly" role="img" aria-label={`Status: ${status.name}`}>
        {icon}
      </span>
    )
  }
  return (
    <StatusMenu
      triggerProps={{ className: statusStyles.button, 'data-celebrate': celebrate ? '' : undefined, 'aria-label': `Status: ${status.name}, change status`, 'data-testid': 'status-button' }}
      statuses={project.statuses ?? []}
      current={issue.statusId}
      onChoose={onChoose}
    >
      {icon}
    </StatusMenu>
  )
}
