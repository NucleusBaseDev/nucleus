import { useId, useState } from 'react'
import { Link } from '@tanstack/react-router'
import type { NestedRow } from '../../../data/issueNesting'
import type { ProjectRow } from '../../../data/issues'
import { useIssues } from '../../../data/issuesHooks'
import type { ViewSearch } from '../../../data/issueView'
import { useKbContext } from '../../../data/kbContext'
import { isDone } from '../attributes'
import { issueParts } from '../issueParts'
import { OrderMenu, type MenuOrder } from '../OrderMenu'
import { HiddenCount, NestedItem, ParentHint, SubIssuesToggle } from '../RowNesting'
import { saveListScroll, setReturnFocus } from '../route'
import { changeStatus, useCelebrating } from '../status'
import { movedTo } from '../undoOffer'
import { useOfferUndo } from '../../undo'
import { useToday } from '../../../ui/clock'
import { Button } from '../../../ui/Button'
import { IssueLine } from '../../../ui/IssueLine'
import { RowPicker } from './RowPicker'
import { rowOpener, type OpenRowPicker } from './useRowPicker'
import { useTouchHold } from './useTouchHold'
import rows from '../../../ui/rows.module.css'
import rowNote from '../../../ui/rowNote.module.css'
import styles from './IssueListRow.module.css'

/**
 * An issue's row in the list: its status, a link to the issue, the "⋯" menu
 * that moves it (button, Shift+F10, long-press), and why its last change failed.
 */
export function IssueListRow({ row, nesting, stacked, onToggle, project, canEdit, order, error, onStatus, picker, closePicker, listView }: {
  row: NestedRow
  /** Whether any row of the list is nested: the arrows then have a column. */
  nesting: boolean
  /** Whether the list has sub-issues, nested or not: a phone then puts titles on their own line. */
  stacked: boolean
  onToggle: () => void
  project: ProjectRow
  canEdit: boolean
  /** What the row's menu does; the menu is there only for who can edit. */
  order: MenuOrder
  error?: string
  /** Called just before the status changes to the one chosen. */
  onStatus: (statusId: string) => void
  picker: OpenRowPicker | null
  closePicker: () => void
  listView: ViewSearch
}) {
  // An issue has a separate picker anchor in each of its label groups.
  const rowId = useId()
  const [menuOpen, setMenuOpen] = useState(false)
  const { held, press } = useTouchHold(() => setMenuOpen(true))
  const { orgId } = useKbContext()
  const issues = useIssues()
  const offerUndo = useOfferUndo()
  const { issue, hidden } = row
  const celebrate = useCelebrating(issue.id)
  const parts = issueParts(issue, project, useToday())
  const status = project.statuses?.find((s) => s.id === issue.statusId)
  const failed = issue.failed ? issues.failedFor(issue.id) : undefined
  const confirmed = !!issue.key && !issue.pending && !issue.failed
  const parentKey = issue.parentId ? issues.parentKey(orgId, issue) : undefined
  // The picker stands beside this element.
  const line = (
    <div>
      <IssueLine
        issueKey={issue.key}
        prefix={project.keyPrefix}
        title={issue.title}
        afterKey={parentKey && <ParentHint parentKey={parentKey} nested={row.depth > 0} />}
        afterTitle={hidden && <HiddenCount done={hidden.filter((r) => isDone(r.issue, project)).length} all={hidden.length} />}
        status={status}
        statuses={project.statuses}
        celebrate={celebrate}
        onStatus={canEdit ? (s) => {
          onStatus(s.id)
          offerUndo(() => changeStatus(issues, orgId, issue, project, s), movedTo(issue, s.name))
        } : undefined}
        {...parts}
        pending={!!issue.pending}
        failed={!!issue.failed}
        phone={stacked ? 'stacked' : 'line'}
        lead={nesting && <SubIssuesToggle name={row.below ? (issue.key ?? issue.title) : undefined} closed={!!hidden} onToggle={onToggle} />}
        open={confirmed ? (main) => (
          <Link
            {...main}
            to="/o/$orgId/issue/$issueKey"
            params={{ orgId, issueKey: issue.key! }}
            state={{ listView }}
            data-movable={canEdit ? '' : undefined}
            data-held={held ? '' : undefined}
            // A held link would otherwise start the browser's link drag, which cancels the hold.
            draggable={canEdit ? false : undefined}
            onPointerDown={canEdit ? press : undefined}
            // A held link would open the browser's own menu on touch screens; the row's menu is the one.
            onContextMenu={canEdit ? (e) => { if ((e.nativeEvent as PointerEvent).pointerType === 'touch') e.preventDefault() } : undefined}
            onKeyDown={(e) => {
              if (canEdit && e.key === 'F10' && e.shiftKey) {
                e.preventDefault()
                setMenuOpen(true)
              }
            }}
            onClick={() => {
              saveListScroll(project.keyPrefix)
              setReturnFocus(issue.id)
            }}
          />
        ) : undefined}
        tail={canEdit && (confirmed ? (
          <OrderMenu
            issueKey={issue.key!}
            order={order}
            open={menuOpen}
            onOpen={setMenuOpen}
            returnFocus={() => rowOpener(rowId, issue.id)}
            className={styles.menuPlace}
            testId="row-menu"
          />
        ) : (
          // Its place stays, so the columns line up.
          <span className={styles.noMenu} aria-hidden="true" />
        ))}
      />
    </div>
  )
  return (
    <NestedItem
      className={rows.row}
      row={row}
      nesting={nesting}
      data-issue-id={issue.id}
      data-picker-row={rowId}
      data-pending={issue.pending ? '' : undefined}
      data-failed={issue.failed ? '' : undefined}
      data-category={status?.category}
      data-overdue={parts.due?.late ? '' : undefined}
      data-testid="issue-row"
    >
      <RowPicker rowId={rowId} which={picker?.rowId === rowId ? picker.which : null} issue={issue} project={project} onClose={closePicker} anchor={line} />
      {failed && (
        <p className={`${rowNote.note} ${rowNote.error}`} data-testid="failed-row">
          <span>Couldn’t save {issue.title}.</span>
          <Button kind="quiet" size="small" onClick={() => issues.retry(failed.commandId)}>
            Retry
          </Button>
          <Button kind="quiet" size="small" onClick={() => issues.discard(failed.commandId)}>
            Discard
          </Button>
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
