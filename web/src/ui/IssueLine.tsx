import type { ReactNode } from 'react'
import { PRIORITY_NAME, type LabelJSON, type Priority, type StatusCategory, type StatusJSON } from '../data/client'
import { Avatar } from './Avatar'
import { DueText } from './DueText'
import { IssueKey } from './IssueKey'
import { LabelChip } from './LabelChip'
import { PriorityIcon } from './PriorityIcon'
import { RowLine, type RowLineProps } from './RowLine'
import { StatusIcon } from './StatusIcon'
import { statusLook } from './statusLook'
import { StatusMenu } from './StatusMenu'
import srOnly from './srOnly.module.css'
import statusStyles from './StatusIcon.module.css'
import styles from './IssueLine.module.css'

/** The values of an issue that its row may show. One left out isn't there at all; null keeps its place, so the columns of a list line up. */
export type IssueLineParts = {
  /** The type's name. */
  type?: string
  labels?: LabelJSON[]
  priority?: Priority
  /** `today` is the day it is written against: the server's, on Today. */
  due?: { date: string; late: boolean; today?: string } | null
  assignee?: { id: string; name: string; deactivated?: boolean } | null
}

export type IssueLineProps = IssueLineParts & Pick<RowLineProps, 'lead' | 'afterTitle' | 'note' | 'ownEnd' | 'tail' | 'open' | 'phone'> & {
  /** Null while the server hasn't given it one: then `prefix`, its project's, stands for it. */
  issueKey: string | null
  prefix?: string
  title: string
  /** Right after the key, such as the parent's. */
  afterKey?: ReactNode
  /** The status as far as the place knows it; `statuses`, the project's, tell a later started one from the first. */
  status?: { id?: string; name: string; category: StatusCategory; waitsForPerson?: boolean }
  statuses?: StatusJSON[] | null
  /** With it the status icon opens the statuses, and this hears of the one chosen. */
  onStatus?: (status: StatusJSON) => void
  /** It has just been done: the icon pulses. */
  celebrate?: boolean
  pending?: boolean
  failed?: boolean
}

/**
 * An issue in a list, the same wherever it is listed (DESIGN, Issue row;
 * FEN-310): status, key, title, type, labels, priority, due date and assignee,
 * always in this order. A place may leave parts out, or end the row with words
 * of its own (`ownEnd`). It knows nothing of the issue's data: see `issueParts`
 * in features/issues. Put it in an item of a `rows.module.css` list.
 */
export function IssueLine({ issueKey, prefix, title, afterKey, status, statuses, onStatus, celebrate = false, pending = false, failed = false, type, labels, priority, due, assignee, afterTitle, ownEnd, ...line }: IssueLineProps) {
  const parts = type || labels?.length || priority || due !== undefined || assignee !== undefined
  return (
    <RowLine
      {...line}
      state={pending || failed ? 'unsaved' : due?.late ? 'overdue' : undefined}
      quiet={pending || status?.category === 'done'}
      icon={status && (onStatus ? (
        <StatusMenu
          triggerProps={{ className: statusStyles.button, 'data-celebrate': celebrate ? '' : undefined, 'aria-label': `Status: ${status.name}, change status`, 'data-testid': 'status-button' }}
          statuses={statuses ?? []}
          current={status.id ?? ''}
          onChoose={onStatus}
        >
          <StatusIcon {...statusLook(status, statuses)} label={null} />
        </StatusMenu>
      ) : (
        <span className={statusStyles.glyph} data-testid="status-readonly">
          <StatusIcon {...statusLook(status, statuses)} label={null} />
        </span>
      ))}
      mark={(issueKey || prefix) && <IssueKey issueKey={issueKey} prefix={prefix} testId="row-key" />}
      afterMark={
        <>
          {/* The button says its status itself; without one the link does. */}
          {status && !onStatus && <span className={srOnly.srOnly}>Status: {status.name}</span>}
          {afterKey}
        </>
      }
      title={title}
      afterTitle={
        <>
          {afterTitle}
          {pending && (
            <span className={styles.saving} aria-hidden="true">
              Saving<i />
            </span>
          )}
        </>
      }
      end={parts && (
        <>
          {type && <span className={styles.typeName} data-testid="row-type">{type}</span>}
          {!!labels?.length && (
            <span className={styles.labels}>
              {labels.map((l) => (
                <LabelChip key={l.id} label={l} />
              ))}
            </span>
          )}
          {priority && (
            <span className={styles.priority}>
              {priority !== 'none' && <PriorityIcon priority={priority} label={`Priority: ${PRIORITY_NAME[priority]}`} />}
            </span>
          )}
          {due !== undefined && (
            <span className={styles.due}>
              {due && (
                <>
                  <span className={srOnly.srOnly}>Due </span>
                  <DueText {...due} />
                </>
              )}
            </span>
          )}
          {assignee !== undefined && (
            <span className={styles.assignee}>
              {assignee && (
                <>
                  <Avatar name={assignee.name} userId={assignee.id} deactivated={assignee.deactivated} />
                  <span className={srOnly.srOnly}>Assigned to {assignee.name}</span>
                </>
              )}
            </span>
          )}
        </>
      )}
      ownEnd={ownEnd}
    />
  )
}
