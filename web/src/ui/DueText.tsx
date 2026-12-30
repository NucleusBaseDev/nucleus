import { formatDue, noonOf } from './dates'
import { CalendarIcon } from './icons'
import srOnly from './srOnly.module.css'
import styles from './DueText.module.css'

type Props = {
  /** The due date, YYYY-MM-DD. */
  date: string
  /** Overdue: drawn in danger, and said. */
  late: boolean
  /** The day it is written against, YYYY-MM-DD: the server's, on Today. The viewer's own day when left out. */
  today?: string
}

/** The due date as written in lists ("Yesterday", "31 Dec"), with a calendar glyph, in a <time>. */
export function DueText({ date, late, today }: Props) {
  return (
    <time className={styles.due} data-testid="due-text" dateTime={date} data-overdue={late ? '' : undefined}>
      <CalendarIcon size={12} />
      {formatDue(date, today ? noonOf(today) : undefined)}
      {late && <span className={srOnly.srOnly}>, overdue</span>}
    </time>
  )
}
