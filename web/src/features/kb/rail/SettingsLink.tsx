import { Link, useRouterState } from '@tanstack/react-router'
import { useKbContext } from '../../../data/kbContext'
import { classes } from '../../../ui/classes'
import { requestHeadingFocusFrom } from '../../../ui/focus'
import { GearIcon } from '../../../ui/icons'
import { useIsPhone } from '../../../ui/useIsPhone'
import { useInSettings, useSettingsHere } from '../../../ui/useSettingsHere'
import navItem from '../../../ui/navItem.module.css'
import styles from './RailFoot.module.css'

/**
 * The one way into the settings area (EXPERIENCE Rail footer): at the last
 * place that fits where the user is. In the area it is marked, and leads to the
 * open screen; on the phone to the menu.
 */
export function SettingsLink() {
  const { orgId, ws } = useKbContext()
  const { here } = useSettingsHere(orgId, ws.id)
  const open = useInSettings()
  const phone = useIsPhone()
  const path = useRouterState({ select: (s) => s.location.pathname })
  const to = open && !phone ? path : '/settings'
  return (
    <Link className={classes(navItem.navItem, styles.settings)} data-focus-ring="inset" to={to} search={here} replace={open}
      aria-current={open ? 'page' : undefined} onClick={to === path ? undefined : requestHeadingFocusFrom} data-testid="settings-link">
      <GearIcon size={17} />
      <span>Settings</span>
    </Link>
  )
}
