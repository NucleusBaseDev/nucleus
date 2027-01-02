// How the app writes dates (EXPERIENCE, Dates and times). DateText draws them;
// web/src/friendlyDates.test.ts refuses other ways of writing one.
//
// A due date is a calendar date written YYYY-MM-DD, with no time and no zone: it
// is formatted in UTC, so it never shifts with the viewer's time zone. A moment
// is a point in time, shown in the viewer's zone. "Today" is the viewer's local date.

const DAY_MS = 86_400_000

const formats = new Map<string, Intl.DateTimeFormat>()

/** A formatter, made once for each look: making one is slow, and every date on the screen is read again at each tick. */
function formatter(options: Intl.DateTimeFormatOptions, locale?: string): Intl.DateTimeFormat {
  // One without a zone keeps the zone it was made in, and a laptop may travel.
  const key = JSON.stringify([locale, options, options.timeZone ? 0 : new Date().getTimezoneOffset()])
  let format = formats.get(key)
  if (!format) formats.set(key, (format = new Intl.DateTimeFormat(locale, options)))
  return format
}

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
  return formatter({ day: 'numeric', month: 'short', ...(sameYear ? {} : { year: 'numeric' }), timeZone: 'UTC' }, locale).format(t)
}

/** A day with its weekday, as Today's header writes it: "Thu 31 December". */
export function formatDay(date: string, locale?: string): string {
  const t = utcDay(date)
  if (Number.isNaN(t)) return date
  const part = (options: Intl.DateTimeFormatOptions) => formatter({ ...options, timeZone: 'UTC' }, locale).format(t)
  return `${part({ weekday: 'short' })} ${part({ day: 'numeric', month: 'long' })}`
}

/** A weekday names one day only this far from today: seven days on it would be today's own. */
const WEEK_DAYS = 6

/**
 * A calendar date in short: "Today", "Tomorrow", "Yesterday", the weekday of the
 * coming days, "2 days ago", else the date. Past days never take a weekday, which
 * could mean the next one. An overdue date counts its days however long ago it was.
 */
export function formatDue(date: string, now: Date = new Date(), { late = false, locale }: { late?: boolean; locale?: string } = {}): string {
  const d = daysFromToday(date, now)
  if (Number.isNaN(d)) return date
  if (d === 0) return 'Today'
  if (d === 1) return 'Tomorrow'
  if (d === -1) return 'Yesterday'
  if (d < 0 && (late || d >= -WEEK_DAYS)) return `${-d} days ago`
  if (d > 0 && d <= WEEK_DAYS) return formatter({ weekday: 'short', timeZone: 'UTC' }, locale).format(utcDay(date))
  return formatDate(date, now, locale)
}

/**
 * A moment in short. Under an hour it counts minutes, also over midnight; hours
 * count only within today. Then "Yesterday", the weekday for 2 to 6 days ago, and
 * the date. A moment ahead of this clock (the server's may be) is "just now".
 */
export function formatMoment(at: Date, now: Date = new Date(), locale?: string): string {
  const minutes = Math.floor((now.getTime() - at.getTime()) / 60_000)
  if (minutes < 1) return 'just now'
  if (minutes < 60) return `${minutes} min ago`
  const day = localToday(at)
  const days = -daysFromToday(day, now)
  // The day the clocks go back has 25 hours.
  if (days === 0) return minutes < 24 * 60 ? `${Math.floor(minutes / 60)} h ago` : 'Today'
  if (days === 1) return 'Yesterday'
  if (days <= WEEK_DAYS) return formatter({ weekday: 'short' }, locale).format(at)
  return formatDate(day, now, locale)
}

/**
 * When something that still lasts began, after "since": the time today ("9:40"),
 * "yesterday", the weekday for 2 to 6 days ago, and the date.
 */
export function formatSince(at: Date, now: Date = new Date(), locale?: string): string {
  const day = localToday(at)
  const days = -daysFromToday(day, now)
  if (days <= 0) return formatClock(at, locale)
  if (days === 1) return 'yesterday'
  if (days <= WEEK_DAYS) return formatter({ weekday: 'short' }, locale).format(at)
  return formatDate(day, now, locale)
}

/** The time of a moment alone, "9:40", where a heading names its day. */
export const formatClock = (at: Date, locale?: string) => formatter({ hour: 'numeric', minute: '2-digit' }, locale).format(at)

/** How long ago a moment was, as a length of time: "40 min", "26 h", and days from 48 hours on ("3 days"). */
export function formatSpan(since: Date, now: Date = new Date()): string {
  const minutes = Math.max(1, Math.floor((now.getTime() - since.getTime()) / 60_000))
  if (minutes < 60) return `${minutes} min`
  const hours = Math.floor(minutes / 60)
  return hours < 48 ? `${hours} h` : `${Math.floor(hours / 24)} days`
}

/** A moment to the second, for a record of what happened: "12 Dec, 14:05:33", with the year when it is another one. */
export function formatExact(at: Date, now: Date = new Date(), locale?: string): string {
  const sameYear = at.getFullYear() === now.getFullYear()
  return formatter({ day: 'numeric', month: 'short', ...(sameYear ? {} : { year: 'numeric' }), hour: 'numeric', minute: '2-digit', second: '2-digit' }, locale).format(at)
}

/** A moment in full: "Saturday 12 December 2026 at 14:05", with the seconds for an exact one. */
export function formatLongMoment(at: Date, { seconds = false, locale }: { seconds?: boolean; locale?: string } = {}): string {
  return formatter({ dateStyle: 'full', timeStyle: seconds ? 'medium' : 'short' }, locale).format(at)
}

/** A UTC midnight as the date it names; `otherwise` outside the years 0100 to 9999. */
function dateOf(time: number, otherwise: string): string {
  const date = new Date(time).toISOString().slice(0, 10)
  return isDate(date) ? date : otherwise
}

/** The date `days` later, or earlier when negative. */
export const addDays = (date: string, days: number) => dateOf(utcDay(date) + days * DAY_MS, date)

/** The same day `months` later or earlier, or the last of a month that has no such day: 31 Jan, then 28 Feb. */
export function addMonths(date: string, months: number): string {
  const [year, month, day] = date.split('-').map(Number)
  const last = new Date(Date.UTC(year, month + months, 0)).getUTCDate()
  return dateOf(Date.UTC(year, month - 1 + months, Math.min(day, last)), date)
}

/** The day of the week, 0 for Monday. */
export const mondayBased = (date: string) => (new Date(utcDay(date)).getUTCDay() + 6) % 7

const utcFormat = (options: Intl.DateTimeFormatOptions) => (date: string, locale?: string) =>
  formatter({ ...options, timeZone: 'UTC' }, locale).format(utcDay(date))

/** The date with its year, as a field shows it: "31 Dec 2026". */
export const formatFullDate = utcFormat({ day: 'numeric', month: 'short', year: 'numeric' })
/** "Thursday 31 December 2026", to be read out. */
export const formatLongDate = utcFormat({ dateStyle: 'full' })
/** "December 2026" */
export const formatMonth = utcFormat({ month: 'long', year: 'numeric' })
/** The name of a weekday, 0 for Monday: a letter or two, or the whole name. */
export const weekdayName = (day: number, style: 'short' | 'long', locale?: string) =>
  formatter({ weekday: style, timeZone: 'UTC' }, locale).format(Date.UTC(2024, 0, 1 + day))
