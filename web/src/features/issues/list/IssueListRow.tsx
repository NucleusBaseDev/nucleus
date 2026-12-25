import { useId } from 'react'
import { Link } from '@tanstack/react-router'
import type { NestedRow } from '../../../data/issueNesting'
import type { ProjectRow } from '../../../data/issues'
import { useIssues } from '../../../data/issuesHooks'
import type { ViewSearch } from '../../../data/issueView'
import { useKbContext } from '../../../data/kbContext'
import { overdue } from '../attributes'
import { NestedItem, SubIssuesToggle } from '../RowNesting'
import { saveListScroll, setReturnFocus } from '../route'
import { changeStatus, useCelebrating } from '../status'
import { RowContent } from './RowContent'
import { RowPicker } from './RowPicker'
import { RowStatus } from './RowStatus'
import type { OpenRowPicker } from './useRowPicker'
import rowNote from '../../../ui/rowNote.module.css'
import button from '../../../ui/button.module.css'
import styles from './IssueListRow.module.css'

/** An issue's row in the list: its status, a link to the issue, and why its last change failed. */
export function IssueListRow({ row, nesting, stacked, onToggle, project, canEdit, error, onStatus, picker, closePicker, listView }: {
  row: NestedRow
  /** Whether any row of the list is nested: the arrows then have a column. */
  nesting: boolean
  /** Whether the list has sub-issues, nested or not: a phone then puts titles on their own line. */
  stacked: boolean
  onToggle: () => void
  project: ProjectRow
  canEdit: boolean
  error?: string
  /** Called just before the status changes to the one chosen. */
  onStatus: (statusId: string) => void
  picker: OpenRowPicker | null
  closePicker: () => void
  listView: ViewSearch
}) {
  // An issue has a separate picker anchor in each of its label groups.
  const rowId = useId()
  const { orgId } = useKbContext()
  const issues = useIssues()
  const { issue, hidden } = row
  const celebrate = useCelebrating(issue.id)
  const late = overdue(issue, project)
  const status = project.statuses?.find((s) => s.id === issue.statusId)
  const failed = issue.failed ? issues.failedFor(issue.id) : undefined
  const confirmed = !!issue.key && !issue.pending && !issue.failed
  const content = <RowContent row={row} project={project} late={late} />
  const line = (
    <div className={styles.line} data-focus-ring="within inset" data-testid="row-line">
      {nesting && <SubIssuesToggle name={row.below ? (issue.key ?? issue.title) : undefined} closed={!!hidden} onToggle={onToggle} />}
      {status && (
        <RowStatus
          issue={issue}
          project={project}
          status={status}
          canEdit={canEdit}
          celebrate={celebrate}
          onChoose={(s) => {
            onStatus(s.id)
            changeStatus(issues, orgId, issue, project, s)
          }}
        />
      )}
      {confirmed ? (
        <Link
          to="/o/$orgId/issue/$issueKey"
          params={{ orgId, issueKey: issue.key! }}
          state={{ listView }}
          className={styles.main}
          data-focus-ring="none"
          data-issue-opener=""
          onClick={() => {
            saveListScroll(project.keyPrefix)
            setReturnFocus(issue.id)
          }}
        >
          {content}
        </Link>
      ) : (
        <span className={styles.main} data-issue-opener="">{content}</span>
      )}
    </div>
  )
  return (
    <NestedItem
      className={styles.row}
      row={row}
      nesting={nesting}
      stacked={stacked}
      data-issue-id={issue.id}
      data-picker-row={rowId}
      data-pending={issue.pending ? '' : undefined}
      data-failed={issue.failed ? '' : undefined}
      data-category={status?.category}
      data-overdue={late ? '' : undefined}
      data-testid="issue-row"
    >
      <RowPicker rowId={rowId} which={picker?.rowId === rowId ? picker.which : null} issue={issue} project={project} onClose={closePicker} anchor={line} />
      {failed && (
        <p className={`${rowNote.note} ${rowNote.error}`} data-testid="failed-row">
          <span>Couldn’t save {issue.title}.</span>
          <button type="button" className={button.quietButton} onClick={() => issues.retry(failed.commandId)}>
            Retry
          </button>
          <button type="button" className={button.quietButton} onClick={() => issues.discard(failed.commandId)}>
            Discard
          </button>
        </p>
      )}
      {error && (
        <p className={`${rowNote.note} ${rowNote.error}`} data-testid="row-error">
          {error}
        </p>
      )}
    </NestedItem>
  )
}
