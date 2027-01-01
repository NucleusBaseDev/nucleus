import { Link, useRouterState } from '@tanstack/react-router'
import type { ReactNode } from 'react'
import { useCan } from '../../data/access'
import { useIssues } from '../../data/issuesHooks'
import { useKbContext } from '../../data/kbContext'
import type { QueueEntry } from '../../data/queue'
import type { TodayIssue } from '../../data/todayGroups'
import type { TodayChange } from '../../data/today'
import { Button } from '../../ui/Button'
import { Claim } from '../../ui/Claim'
import { DateText } from '../../ui/DateText'
import { PageIcon } from '../../ui/icons'
import { IssueLine, type IssueLineParts } from '../../ui/IssueLine'
import { Pill } from '../../ui/Pill'
import { RowLine } from '../../ui/RowLine'
import { issueParts, movedTo } from '../issues'
import { useOfferUndo } from '../undo'
import { useIsPhone } from '../../ui/useIsPhone'
import { changeWords } from './changeWords'
import rowList from '../../ui/rows.module.css'
import rowNote from '../../ui/rowNote.module.css'
import srOnly from '../../ui/srOnly.module.css'
import styles from './TodayRow.module.css'

/** What every issue row of Today needs, whatever its group. */
export type RowProps = {
  item: TodayIssue
  /** Why its last change was refused. */
  error?: string
  /** The user changes it again. */
  onChange: () => void
  onFocus: () => void
}

/** Due: type, priority, due date and assignee. `today` is the server's. */
export function DueRow({ today, ...row }: RowProps & { today: string }) {
  const { type, priority, due, assignee } = issueParts(row.item.issue, row.item.project, today)
  return <IssueRowOf {...row} parts={{ type, priority, due, assignee }} />
}

/** Needs you: what it waits for, and since when. */
export function NeedsYouRow(row: RowProps) {
  const { issue, statuses, since } = row.item
  return (
    <IssueRowOf {...row} ownEnd={
      <span className={styles.end}>
        <Pill tone="waits">{statuses.find((s) => s.id === issue.statusId)?.name}</Pill>
        {since && <DateText at={since} since />}
      </span>
    } />
  )
}

/** Agents at work: who has it, and for how long. */
export function AtWorkRow(row: RowProps) {
  const { claim } = row.item.issue
  return <IssueRowOf {...row} ownEnd={claim && <span className={styles.end}><Claim holder={claim.holder} claimedAt={claim.claimedAt} lastWriteAt={claim.lastWriteAt} /></span>} />
}

/** Changed since you last looked: what happened to an issue. */
export function ChangedIssueRow({ change, ...row }: RowProps & { change: TodayChange }) {
  return <IssueRowOf {...row} ownEnd={<WhatChanged change={change} />} />
}

const WhatChanged = ({ change }: { change: TodayChange }) => <span className={`${styles.end} ${styles.changed}`} data-testid="what-changed">{changeWords(change)}</span>

/** A changed page: a page icon, and "Page" in place of the key, which the phone has no room for. */
export function ChangedPageRow({ change }: { change: TodayChange }) {
  const { orgId } = useKbContext()
  const phone = useIsPhone()
  return (
    <li className={rowList.row} data-testid="today-row" data-today-item={change.itemId}>
      <RowLine
        icon={<PageIcon size={16} />}
        mark={phone ? undefined : 'Page'}
        afterMark={phone && <span className={srOnly.srOnly}>Page</span>}
        title={change.itemName}
        ownEnd={<WhatChanged change={change} />}
        open={(main) => <Link {...main} to="/o/$orgId/page/$pageId" params={{ orgId, pageId: change.itemId }} />}
      />
    </li>
  )
}

/** An issue of Today: the shared row, and why it or its last change wasn't saved. */
function IssueRowOf({ item: { issue, statuses, project, workspace }, error, onChange, onFocus, parts, ownEnd }: RowProps & { parts?: IssueLineParts; ownEnd?: ReactNode }) {
  const { orgId, ws } = useKbContext()
  const issues = useIssues()
  const offerUndo = useOfferUndo()
  const start = useRouterState({ select: (s) => !s.location.pathname.endsWith('/today') })
  const canEdit = useCan(orgId, { workspaceId: project.workspaceId || workspace.id, projectId: project.id })
  const failed = issue.failed ? issues.failedFor(issue.id) : undefined
  const confirmed = !!issue.key && !issue.pending && !issue.failed
  return (
    <li className={rowList.row} data-testid="today-row" data-today-item={issue.id} data-issue-id={issue.id} data-overdue={parts?.due?.late || undefined} data-pending={issue.pending || undefined} onFocus={onFocus}>
      <IssueLine
        issueKey={issue.key}
        prefix={project.keyPrefix}
        title={issue.title}
        status={statuses.find((s) => s.id === issue.statusId)}
        statuses={statuses}
        onStatus={canEdit && confirmed ? (to) => {
          onChange()
          offerUndo(() => issues.setStatus(orgId, issue.id, to.id), movedTo(issue, to.name))
        } : undefined}
        {...parts}
        ownEnd={ownEnd}
        pending={!!issue.pending}
        failed={!!issue.failed}
        open={confirmed ? (main) => <Link {...main} to="/o/$orgId/issue/$issueKey" params={{ orgId, issueKey: issue.key! }} state={{ fromToday: { wsId: ws.id, start } }} /> : undefined}
      />
      {failed && <NotSaved title={issue.title} commandId={failed.commandId} />}
      {error && <p className={`${rowNote.note} ${rowNote.error}`} role="alert">{error}</p>}
    </li>
  )
}

/** An issue added on Today that isn't saved yet, in a project that isn't available. */
export function UnsavedRow({ entry, today }: { entry: QueueEntry; today: string }) {
  const title = String(entry.payload.title)
  const date = entry.meta?.todayDate
  const failed = entry.state === 'failed'
  return (
    <li className={rowList.row} data-testid="today-row" data-today-item={entry.target}>
      <IssueLine issueKey={null} title={title} due={date ? { date, late: date < today, today } : null} pending={!failed} failed={failed} />
      <p className={rowNote.note}>Its project isn’t available.</p>
      {failed && <NotSaved title={title} commandId={entry.commandId} />}
    </li>
  )
}

function NotSaved({ title, commandId }: { title: string; commandId: string }) {
  const issues = useIssues()
  return (
    <p className={`${rowNote.note} ${rowNote.error}`} role="alert">
      Couldn’t save {title}. <Button kind="quiet" size="small" onClick={() => issues.retry(commandId)}>Retry</Button> <Button kind="quiet" size="small" onClick={() => issues.discard(commandId)}>Discard</Button>
    </p>
  )
}
