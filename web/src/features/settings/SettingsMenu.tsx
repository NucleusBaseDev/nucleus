import { Link, useRouterState } from '@tanstack/react-router'
import { useId } from 'react'
import { requestHeadingFocusFrom } from '../../ui/focus'
import { ChevronRightIcon } from '../../ui/icons'
import { insideSettings, useSettingsGroups } from './settingsPlace'
import navItem from '../../ui/navItem.module.css'
import styles from './SettingsMenu.module.css'

/**
 * The menu of the settings area (EXPERIENCE Settings area): beside the open
 * screen, which it marks, or with `alone` the phone's first screen. Beside it,
 * an entry replaces the open one in the history; on the phone each opens over
 * the menu, so Back returns to it.
 */
export function SettingsMenu({ alone = false }: { alone?: boolean }) {
  const groups = useSettingsGroups()
  const path = useRouterState({ select: (s) => s.location.pathname.replace(/\/$/, '') })
  const key = useRouterState({ select: (s) => s.location.state.__TSR_key })
  const id = useId()
  return (
    <nav className={styles.menu} aria-label="Settings menu" data-alone={alone || undefined}>
      {groups.map((g) => (
        <div key={g.label} className={styles.group}>
          <p className={styles.label} id={`${id}-${g.label}`}>{g.label}</p>
          <ul className={styles.entries} aria-labelledby={`${id}-${g.label}`}>
            {g.entries.map((e) => {
              const open = e.to === path
              return (
                <li key={e.to} className={navItem.navRow}>
                  <Link className={navItem.navItem} data-focus-ring="inset" to={e.to} search={e.search}
                    {...(alone ? { state: { settingsMenu: key } } : insideSettings)}
                    aria-current={open ? 'page' : undefined} onClick={open ? undefined : requestHeadingFocusFrom}>
                    <span className={styles.name}>{e.label}</span>
                    {alone && <ChevronRightIcon size={16} />}
                  </Link>
                </li>
              )
            })}
          </ul>
        </div>
      ))}
    </nav>
  )
}
