import { useNow } from './clock'
import { formatDue, formatLongDate, isDate } from './dates'

/** A due date in words for an accessible name: as it is drawn, then in full. '' for none. */
export function useDueWords(date: string, late: boolean): string {
  const words = useNow((now) => formatDue(date, now, { late }))
  if (!isDate(date)) return date
  return `${words}, ${formatLongDate(date)}${late ? ', overdue' : ''}`
}
