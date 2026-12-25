import { Link } from '@tanstack/react-router'
import { useKbContext } from '../../../data/kbContext'
import { requestHeadingFocus } from '../../../ui/focus'
import { AuditIcon, SunIcon } from '../../../ui/icons'
import { ActivityNav } from '../../activity'
import { SearchNav } from '../../search'
import styles from './RailNav.module.css'
import navItem from '../../../ui/navItem.module.css'

/** The rail's nav rows: Today with its count, Search, Activity, and for root the Audit log. */
export function RailNav({ onToday, todayCount, root }: { onToday: boolean; todayCount: number | undefined; root: boolean }) {
  const { orgId, ws } = useKbContext()
  return (
    <div className={styles.railNav} data-testid="rail-nav">
      <div className={navItem.navRow}>
        <Link className={navItem.navItem} data-focus-ring="inset" data-nav-item="" to="/o/$orgId/w/$wsId/today" params={{ orgId, wsId: ws.id }} aria-current={onToday ? 'page' : undefined}
          aria-label={todayCount === undefined ? 'Today' : `Today, ${todayCount} ${todayCount === 1 ? 'issue' : 'issues'}`} onClick={requestHeadingFocus} data-testid="nav-today">
          <SunIcon size={17} />
          <span>Today</span>
          {todayCount !== undefined && <span className={navItem.navCount} aria-hidden="true" data-testid="today-count">{todayCount}</span>}
        </Link>
      </div>

      <SearchNav />

      <ActivityNav />

      {root && (
        <div className={navItem.navRow}>
          <Link className={navItem.navItem} data-focus-ring="inset" data-nav-item="" to="/audit" search={{ org: orgId }} onClick={requestHeadingFocus} data-testid="nav-audit">
            <AuditIcon size={17} />
            <span>Audit log</span>
          </Link>
        </div>
      )}
    </div>
  )
}
