import type { ReactNode } from 'react'
import { classes } from './classes'
import styles from './RowLine.module.css'

/** What the part of a row that opens its item is given: spread it on a link. */
export type RowMain = { className: string; children: ReactNode; 'data-focus-ring': 'none'; 'data-issue-opener': '' }

export type RowLineProps = {
  /** Before the icon, such as the arrow of a parent. */
  lead?: ReactNode
  /** In the first column: a status, or what the item is. */
  icon?: ReactNode
  /** In the second column: an issue's key, or a word such as "Page". */
  mark?: ReactNode
  /** Right after the mark. */
  afterMark?: ReactNode
  title: ReactNode
  /** Right after the title. */
  afterTitle?: ReactNode
  /** A second line under the title. */
  note?: ReactNode
  /** At the right. `ownEnd` is for words or pills of any length: they are cut before the title is. */
  end?: ReactNode
  ownEnd?: ReactNode
  /** After everything, outside what opens the item, such as a "⋯" button. */
  tail?: ReactNode
  /** Draws what opens the item, such as `(main) => <Link {...main} to=… />`. Without it the row opens nothing. */
  open?: (main: RowMain) => ReactNode
  /** Not saved yet or refused, or overdue: its fill. */
  state?: 'unsaved' | 'overdue'
  /** The title steps back: the item is done, or not saved yet. */
  quiet?: boolean
  /** On the phone: all on one line, the title on a line of its own above the rest, or that with a title of up to two lines. */
  phone?: 'line' | 'stacked' | 'wrapped'
}

/**
 * The line of a row in a list of issues and pages (DESIGN, Issue row): the
 * columns, the hover and the phone's layout. An issue is an `IssueLine`, which
 * fills this one. A click anywhere but on a control of the row opens the item:
 * the link reaches over the whole line, behind the controls.
 */
export function RowLine({ lead, icon, mark, afterMark, title, afterTitle, note, end, ownEnd, tail, open, state, quiet = false, phone = 'line' }: RowLineProps) {
  const main: RowMain = {
    className: styles.main,
    'data-focus-ring': 'none',
    'data-issue-opener': '',
    children: (
      <>
        {mark && <span className={styles.mark}>{mark}</span>}
        {afterMark}
        <span className={styles.words}>
          <span className={styles.title} data-testid="row-title">{title}</span>
          {note && <span className={styles.note} data-testid="row-note">{note}</span>}
        </span>
        {afterTitle}
        {end && <span className={styles.end}>{end}</span>}
        {ownEnd && <span className={classes(styles.end, styles.own)}>{ownEnd}</span>}
      </>
    ),
  }
  return (
    <div className={styles.line} data-focus-ring="within inset" data-state={state} data-quiet={quiet ? '' : undefined} data-note={note ? '' : undefined} data-phone={phone} data-testid="row-line">
      {lead}
      <span className={styles.icon}>{icon}</span>
      {open ? open(main) : <span {...main} />}
      {tail}
    </div>
  )
}
