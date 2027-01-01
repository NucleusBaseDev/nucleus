import { useKbContext } from '../../data/kbContext'
import { useToday, waiting } from '../../data/todayHooks'

/**
 * The number on Today, in the rail and the tab bar: what waits for the user.
 * While Today is open its screen owns the fetching, and this observes its cache.
 */
export function useTodayCount(onScreen: boolean): number | undefined {
  const { ws, todayAll = false } = useKbContext()
  const today = useToday(todayAll ? '' : ws.id, 'light', !onScreen)
  return today.query.data && waiting(today)
}

/** The accessible name of a link to Today that shows its number. */
export const todayLabel = (count: number | undefined) => (count === undefined ? 'Today' : `Today, ${count} ${count === 1 ? 'issue' : 'issues'}`)
