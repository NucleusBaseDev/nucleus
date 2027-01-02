import { Link } from '@tanstack/react-router'
import { useKbContext } from '../../../data/kbContext'
import { requestHeadingFocus } from '../../../ui/focus'
import { SunIcon } from '../../../ui/icons'
import { ActivityNav } from '../../activity'
import { SearchNav } from '../../search'
import { todayLabel } from '../../today'
import styles from './RailNav.module.css'
import navItem from '../../../ui/navItem.module.css'

/** The rail's nav rows: Today with its count, Search and Activity. */
export function RailNav({ onToday, todayCount }: { onToday: boolean; todayCount: number | undefined }) {
  const { orgId, ws } = useKbContext()
  return (
    <div className={styles.railNav} data-testid="rail-nav">
      <div className={navItem.navRow}>
        <Link className={navItem.navItem} data-focus-ring="inset" data-nav-item="" to="/o/$orgId/w/$wsId/today" params={{ orgId, wsId: ws.id }} aria-current={onToday ? 'page' : undefined}
          aria-label={todayLabel(todayCount)} onClick={requestHeadingFocus} data-testid="nav-today">
          <SunIcon size={17} />
          <span>Today</span>
          {todayCount !== undefined && <span className={navItem.navCount} aria-hidden="true" data-testid="today-count">{todayCount}</span>}
        </Link>
      </div>

      <SearchNav />

      <ActivityNav />
    </div>
  )
}
