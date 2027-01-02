import type { ReactNode } from 'react'
import { classes } from './classes'
import { useNow } from './clock'
import { formatClock, formatDay, formatDue, formatExact, formatFullDate, formatLongDate, formatLongMoment, formatMoment, formatSince, isDate, noonOf } from './dates'
import srOnly from './srOnly.module.css'
import styles from './DateText.module.css'

type Look = {
  /** For a record of what happened: the date, and for a moment the time, in place of words such as "Yesterday". */
  exact?: boolean
  /** The keyboard stops at it to show the full date. Only for a date that stands alone, never in a list. */
  tabStop?: boolean
  /** An icon before it. */
  icon?: ReactNode
  /** More about it, for screen readers. */
  children?: ReactNode
  className?: string
  'data-testid'?: string
}

type MomentProps = Look & {
  /** A point in time, as the server writes it or in milliseconds. */
  at: string | number
  /** It follows a word, such as "Updated": "yesterday", without the capital. */
  afterWord?: boolean
  /** For a state that lasts: since when ("since 9:40"). */
  since?: boolean
  /** Under a heading that names its day: the time alone ("9:40"). */
  clock?: boolean
}

type DayProps = Look & {
  /** A calendar date, YYYY-MM-DD, without a time zone. */
  date: string
  /** The day it is written against, YYYY-MM-DD: the server's, on Today. The viewer's own day when left out. */
  today?: string
  /** Overdue: it counts its days however long ago it was. */
  late?: boolean
  /** The day a screen is about, with its weekday: "Thu 31 December". */
  heading?: boolean
  /** Added to the full date, such as "(UTC)". */
  note?: string
}

/**
 * Every date in the app (EXPERIENCE, Dates and times): a moment (`at`) or a
 * calendar date (`date`). It changes by itself as time passes. DateTip shows the
 * full date on hover, focus or a long press; a screen reader always gets it.
 */
export function DateText(props: MomentProps | DayProps) {
  return 'at' in props ? <Moment {...props} /> : <Day {...props} />
}

function Moment({ at, afterWord = false, since = false, clock = false, ...look }: MomentProps) {
  const time = new Date(at)
  const valid = !Number.isNaN(time.getTime())
  const text = useNow((now) => {
    if (!valid) return ''
    if (clock) return formatClock(time)
    if (since) return `since ${formatSince(time, now)}`
    return look.exact ? formatExact(time, now) : formatMoment(time, now)
  })
  if (!valid) return null
  return <Time {...look} dateTime={time.toISOString()} text={afterWord && text === 'Yesterday' ? 'yesterday' : text} full={formatLongMoment(time, { seconds: look.exact })} />
}

function Day({ date, today, late, heading = false, note, ...look }: DayProps) {
  const text = useNow((now) => {
    if (!isDate(date)) return date
    if (heading) return formatDay(date)
    return look.exact ? formatFullDate(date) : formatDue(date, today ? noonOf(today) : now, { late })
  })
  // A value that is no date, from an older version: as it is.
  if (!isDate(date)) return <>{date}</>
  const full = formatLongDate(date)
  return <Time {...look} late={late} exact={look.exact || heading} dateTime={date} text={text} full={note ? `${full} ${note}` : full} />
}

function Time({ late = false, exact = false, tabStop = false, icon, children, className, dateTime, text, full, 'data-testid': testId }: Look & { late?: boolean; dateTime: string; text: string; full: string }) {
  return (
    <time className={classes(styles.date, className)} dateTime={dateTime} data-full-date={full} data-overdue={late ? '' : undefined} tabIndex={tabStop ? 0 : undefined} data-testid={testId}>
      {icon}
      {/* Words such as "Tomorrow" say more than the date; a date in short would only say it twice. */}
      {exact ? <span aria-hidden="true">{text}</span> : text}
      <span className={srOnly.srOnly}>{exact ? full : `, ${full}`}</span>
      {children}
    </time>
  )
}
