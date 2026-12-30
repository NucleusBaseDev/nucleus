// Due dates (BEN-42, FEN-62): calendar dates written YYYY-MM-DD, with no time
// and no zone. They are shown with Intl.DateTimeFormat in UTC, so a date never
// shifts with the viewer's time zone; "today" is the viewer's local date.

const DAY_MS = 86_400_000

/** A YYYY-MM-DD date as the UTC midnight it names; NaN when it is not one. */
function utcDay(date: string): number {
  const m = /^(\d{4})-(\d{2})-(\d{2})$/.exec(date)
  if (!m) return NaN
  const t = Date.UTC(Number(m[1]), Number(m[2]) - 1, Number(m[3]))
  return new Date(t).toISOString().slice(0, 10) === date ? t : NaN
}

/** Whether s is a real calendar date written YYYY-MM-DD. */
export const isDate = (s: string) => !Number.isNaN(utcDay(s))

/** The viewer's local date, YYYY-MM-DD. */
export function localToday(now: Date = new Date()): string {
  const p = (n: number) => String(n).padStart(2, '0')
  return `${now.getFullYear()}-${p(now.getMonth() + 1)}-${p(now.getDate())}`
}

/** Local noon of a YYYY-MM-DD date: the "now" of a day the server names. */
export const noonOf = (date: string) => new Date(`${date}T12:00:00`)

/** The local date `days` after now's, YYYY-MM-DD. */
export function localDayAfter(days: number, now: Date = new Date()): string {
  return localToday(new Date(now.getFullYear(), now.getMonth(), now.getDate() + days))
}

/** Days from the viewer's today to the date: negative in the past. */
export function daysFromToday(date: string, now: Date = new Date()): number {
  return Math.round((utcDay(date) - utcDay(localToday(now))) / DAY_MS)
}

/** A due date before the viewer's today, on an issue not in a done-category status (DESIGN Overdue). */
export function isOverdue(date: string | undefined, done: boolean, now: Date = new Date()): boolean {
  return !!date && !done && isDate(date) && date < localToday(now)
}

/** The date written out, in UTC: "31 Dec", or "31 Dec 2027" outside the current year. */
export function formatDate(date: string, now: Date = new Date(), locale?: string): string {
  const t = utcDay(date)
  if (Number.isNaN(t)) return date
  const sameYear = date.slice(0, 4) === localToday(now).slice(0, 4)
  return new Intl.DateTimeFormat(locale, { day: 'numeric', month: 'short', ...(sameYear ? {} : { year: 'numeric' }), timeZone: 'UTC' }).format(t)
}

/** A day with its weekday, as Today's header writes it: "Wed · 25 Nov". */
export function formatDay(date: string, locale?: string): string {
  const t = utcDay(date)
  if (Number.isNaN(t)) return date
  const weekday = new Intl.DateTimeFormat(locale, { weekday: 'short', timeZone: 'UTC' }).format(t)
  return `${weekday} · ${formatDate(date, noonOf(date), locale)}`
}

/**
 * A due date as lists show it: "Today", "Tomorrow", "Yesterday", "2 days ago"
 * (overdue is written relatively, DESIGN Overdue), else the date.
 */
export function formatDue(date: string, now: Date = new Date(), locale?: string): string {
  const d = daysFromToday(date, now)
  if (Number.isNaN(d)) return date
  if (d === 0) return 'Today'
  if (d === 1) return 'Tomorrow'
  if (d === -1) return 'Yesterday'
  if (d < 0) return `${-d} days ago`
  return formatDate(date, now, locale)
}
