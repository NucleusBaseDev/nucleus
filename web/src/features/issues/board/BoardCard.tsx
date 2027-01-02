import { Link } from '@tanstack/react-router'
import type { PointerEvent as ReactPointerEvent } from 'react'
import type { IssueRow, ProjectRow } from '../../../data/issues'
import type { GroupField, ListGroup, ViewSearch } from '../../../data/issueView'
import { useKbContext } from '../../../data/kbContext'
import { overdue } from '../attributes'
import { CardMenu } from '../CardMenu'
import type { MenuOrder } from '../OrderMenu'
import { useToday } from '../../../ui/clock'
import { CardContent } from './CardContent'
import rowNote from '../../../ui/rowNote.module.css'
import dropLine from '../../../ui/dropLine.module.css'
import styles from './BoardCard.module.css'

/** An issue's card on the board: a link to the issue, its "⋯" menu, and why its last change was refused. */
export function BoardCard({ issue, project, column, groups, field, movable, order, dragging, lifted, dropBefore, error, menuOpen, onMenu, onPress, onOpen, onMove, listView }: {
  issue: IssueRow
  project: ProjectRow
  column: ListGroup
  groups: ListGroup[]
  field: GroupField
  movable: boolean
  order: MenuOrder
  dragging: boolean
  lifted: boolean
  dropBefore: boolean
  error?: string
  menuOpen: boolean
  onMenu: (open: boolean) => void
  onPress: (e: ReactPointerEvent<HTMLElement>) => void
  onOpen: (e: { preventDefault: () => void }) => void
  onMove: (to: string) => void
  listView: ViewSearch
}) {
  const { orgId } = useKbContext()
  const late = overdue(issue, project, useToday())
  const status = project.statuses?.find((s) => s.id === issue.statusId)
  const confirmed = !!issue.key && !issue.pending && !issue.failed
  const content = <CardContent issue={issue} project={project} late={late} />
  return (
    <>
      {dropBefore && <li className={dropLine.line} data-testid="board-drop-line" aria-hidden="true" />}
      <li
        className={styles.card}
        data-focus-ring="within"
        data-issue-id={issue.id}
        data-overdue={late ? '' : undefined}
        data-category={status?.category}
        data-pending={issue.pending ? '' : undefined}
        data-dragging={dragging ? '' : undefined}
        data-lifted={lifted ? '' : undefined}
        data-movable={movable && confirmed ? '' : undefined}
        onPointerDown={movable && confirmed ? onPress : undefined}
        onDragStart={movable ? (e) => e.preventDefault() : undefined}
        // A held link would open the browser's own menu on touch screens; the card's menu is the one.
        onContextMenu={movable ? (e) => { if (lifted || (e.nativeEvent as PointerEvent).pointerType === 'touch') e.preventDefault() } : undefined}
        data-testid="board-card"
      >
        {confirmed ? (
          <Link
            to="/o/$orgId/issue/$issueKey"
            params={{ orgId, issueKey: issue.key! }}
            state={{ listView }}
            className={styles.cardMain}
            data-focus-ring="none"
            data-issue-opener=""
            draggable={false}
            onClick={onOpen}
            onKeyDown={(e) => {
              if (movable && e.key === 'F10' && e.shiftKey) {
                e.preventDefault()
                onMenu(true)
              }
            }}
            onContextMenu={(e) => {
              if (movable && e.nativeEvent instanceof PointerEvent && e.nativeEvent.pointerType === 'touch') e.preventDefault()
            }}
          >
            {content}
          </Link>
        ) : (
          <span className={styles.cardMain} data-issue-opener="">{content}</span>
        )}
        {movable && confirmed && (
          <CardMenu
            issueId={issue.id}
            issueKey={issue.key!}
            column={column}
            groups={groups}
            field={field}
            order={order}
            open={menuOpen}
            onOpen={onMenu}
            onMove={onMove}
          />
        )}
        {error && (
          <p className={`${rowNote.error} ${styles.cardError}`} role="alert" data-testid="card-error">
            {error}
          </p>
        )}
      </li>
    </>
  )
}
