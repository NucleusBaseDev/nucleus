import { actorName } from '../../../data/activity'
import type { IssueRef, IssueRow } from '../../../data/issues'
import type { StatusJSON } from '../../../data/client'
import { DateText } from '../../../ui/DateText'
import { Pill } from '../../../ui/Pill'
import styles from './CheckLine.module.css'

/** Under the title of an issue that waits for a person: its status, since when and from whom. */
export function CheckLine({ issue, status, server }: { issue: IssueRow; status: StatusJSON; server?: IssueRef }) {
  // What the server said is about the status it had then.
  const into = server?.statusId === issue.statusId ? server.intoStatus : undefined
  return (
    <p className={styles.line} data-testid="check-line">
      <Pill tone="waits">{status.name}</Pill>{' '}
      {into && (
        <span>
          <DateText at={into.at} since tabStop />, from {(into.actorKind === 'agent' && into.client) || actorName(into)}
        </span>
      )}
    </p>
  )
}
