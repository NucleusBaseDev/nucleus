import { useEffect, useId, useRef, useState, type KeyboardEvent } from 'react'
import { announce } from './announce'
import { IconButton } from './Button'
import { addDays, addMonths, formatLongDate, formatMonth, isDate, localToday, mondayBased } from './dates'
import { ArrowLeftIcon, ArrowRightIcon } from './icons'
import srOnly from './srOnly.module.css'
import styles from './MonthGrid.module.css'

/** The first day of the viewer's week, 0 for Monday: from the browser's language, else Monday. */
function firstWeekday(locale: string): number {
  // Newer than TypeScript's own types; older browsers have weekInfo or nothing.
  const week = new Intl.Locale(locale) as Intl.Locale & { getWeekInfo?: () => { firstDay: number }; weekInfo?: { firstDay: number } }
  return ((week.getWeekInfo?.() ?? week.weekInfo)?.firstDay ?? 1) - 1
}

/** The seven days from the first one: a letter or two to show, and the whole name. */
function weekdays(first: number, locale: string) {
  const name = (style: 'short' | 'long', day: number) => new Intl.DateTimeFormat(locale, { weekday: style, timeZone: 'UTC' }).format(Date.UTC(2024, 0, 1 + day))
  return Array.from({ length: 7 }, (_, i) => ({ short: name('short', first + i), long: name('long', first + i) }))
}

/**
 * One month to choose a day from (the WAI-ARIA date grid). Dates are
 * YYYY-MM-DD, without a time zone. Arrows move by day and week, Home and End
 * within the week, Page Up and Page Down by month, with Shift by year; Enter
 * or Space chooses. Something to type a date in may stand above it.
 */
export function MonthGrid({ value, onChoose, min, max, autoFocus = false, locale = new Intl.DateTimeFormat().resolvedOptions().locale }: {
  /** The chosen day, or '' for none. */
  value: string
  onChoose: (date: string) => void
  /** The first and the last day that can be chosen. */
  min?: string
  max?: string
  /** The focus starts on the chosen day, else on today. */
  autoFocus?: boolean
  /** The language of the names and the first day of the week. The browser's, unless given. */
  locale?: string
}) {
  const today = localToday()
  const within = (date: string) => (min && date < min ? min : max && date > max ? max : date)
  // The day the keys are on; its month is the one shown.
  const [at, setAt] = useState(() => within(isDate(value) ? value : today))
  const grid = useRef<HTMLTableElement>(null)
  const byKey = useRef(autoFocus)
  const id = useId()
  useEffect(() => {
    if (!byKey.current) return
    byKey.current = false
    grid.current?.querySelector<HTMLElement>('[data-date][tabindex="0"]')?.focus()
  }, [at])

  const first = firstWeekday(locale)
  const start = at.slice(0, 8) + '01'
  const before = (mondayBased(start) - first + 7) % 7
  const days = Math.round((Date.parse(addMonths(start, 1)) - Date.parse(start)) / 86_400_000)
  const weeks = Array.from({ length: Math.ceil((before + days) / 7) }, (_, w) =>
    Array.from({ length: 7 }, (_, d) => {
      const day = w * 7 + d - before
      return day < 0 || day >= days ? null : addDays(start, day)
    }))

  const inWeek = (mondayBased(at) - first + 7) % 7
  const onKey = (e: KeyboardEvent) => {
    const to = {
      ArrowLeft: () => addDays(at, -1),
      ArrowRight: () => addDays(at, 1),
      ArrowUp: () => addDays(at, -7),
      ArrowDown: () => addDays(at, 7),
      Home: () => addDays(at, -inWeek),
      End: () => addDays(at, 6 - inWeek),
      PageUp: () => addMonths(at, e.shiftKey ? -12 : -1),
      PageDown: () => addMonths(at, e.shiftKey ? 12 : 1),
    }[e.key]
    if (to) {
      byKey.current = true
      setAt(within(to()))
    } else if (e.key === 'Enter' || e.key === ' ') onChoose(at)
    else return
    e.preventDefault()
  }
  const turn = (months: number) => {
    const next = within(addMonths(at, months))
    setAt(next)
    announce(formatMonth(next, locale))
  }
  const noEarlier = !!min && start <= min
  const noLater = !!max && addMonths(start, 1) > max
  return (
    <div className={styles.month}>
      <div className={styles.monthHead}>
        <IconButton size="small" aria-label="Previous month" unavailable={noEarlier ? 'There is nothing to choose before it.' : undefined} onClick={() => turn(-1)}><ArrowLeftIcon size={15} /></IconButton>
        <span className={styles.title} id={`${id}-title`}>{formatMonth(at, locale)}</span>
        <IconButton size="small" aria-label="Next month" unavailable={noLater ? 'There is nothing to choose after it.' : undefined} onClick={() => turn(1)}><ArrowRightIcon size={15} /></IconButton>
      </div>
      <table ref={grid} className={styles.grid} role="grid" aria-labelledby={`${id}-title`} onKeyDown={onKey}>
        <thead>
          <tr>
            {weekdays(first, locale).map((day) => (
              <th key={day.long} scope="col">
                <span aria-hidden="true">{day.short}</span>
                <span className={srOnly.srOnly}>{day.long}</span>
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {weeks.map((week, w) => (
            <tr key={w}>
              {week.map((date, d) => {
                if (!date) return <td key={d} />
                const off = within(date) !== date
                return (
                  <td
                    key={d}
                    role="gridcell"
                    className={styles.day}
                    tabIndex={date === at ? 0 : -1}
                    data-date={date}
                    data-focus-ring="self"
                    aria-label={formatLongDate(date, locale)}
                    aria-selected={date === value}
                    aria-current={date === today ? 'date' : undefined}
                    aria-disabled={off || undefined}
                    onClick={() => !off && onChoose(date)}
                  >
                    {Number(date.slice(8))}
                  </td>
                )
              })}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )
}
