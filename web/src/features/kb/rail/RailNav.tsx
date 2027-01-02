import { Link } from '@tanstack/react-router'
import { useContext } from 'react'
import { useKbContext } from '../../../data/kbContext'
import { requestHeadingFocus } from '../../../ui/focus'
import { CommandIcon, SunIcon } from '../../../ui/icons'
import { PhoneMenuContext } from '../../../ui/phoneMenu'
import { ActivityNav } from '../../activity'
import { openPalette } from '../../palette'
import { SearchNav } from '../../search'
import { todayLabel } from '../../today'
import styles from './RailNav.module.css'
import navItem from '../../../ui/navItem.module.css'

/** The rail's nav rows: Today with its count, Search and Activity. In the phone's menu also the command palette, which has no keys there. */
export function RailNav({ onToday, todayCount }: { onToday: boolean; todayCount: number | undefined }) {
  const { orgId, ws } = useKbContext()
  const leaveMenu = useContext(PhoneMenuContext)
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

      {leaveMenu && (
        <div className={navItem.navRow}>
          {/* The menu closes first, so that Cancel in the palette finds the Menu button to return to. */}
          <button type="button" className={`${navItem.navItem} ${styles.palette}`} data-focus-ring="inset" data-nav-item="" onClick={() => leaveMenu(openPalette)} data-testid="nav-palette">
            <CommandIcon size={17} />
            <span>Command palette</span>
          </button>
        </div>
      )}
    </div>
  )
}
