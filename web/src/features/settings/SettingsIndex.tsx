import { Navigate, useRouterState } from '@tanstack/react-router'
import { useSession } from '../../data/queries'
import { lastSettingsEntry } from '../../data/settingsEntries'
import { useIsPhone } from '../../ui/useIsPhone'
import { SettingsMenuScreen } from './SettingsArea'
import { insideSettings, keptForMenu, useSettingsGroups, useSettingsPlace } from './settingsPlace'

/** /settings: the menu on the phone. Beside a menu that always shows, the screen the user had open last, if it is still for them. */
export function SettingsIndex() {
  const phone = useIsPhone()
  const { levels, search: now } = useSettingsPlace()
  const groups = useSettingsGroups()
  const userId = useSession().data?.user?.id ?? ''
  const key = useRouterState({ select: (s) => s.location.state.__TSR_key })
  // Back from a screen where another level was chosen: the menu goes on with that one.
  const kept = keptForMenu(key, now)
  if (kept) return <Navigate to="/settings" search={kept} {...insideSettings} />
  if (phone) return <SettingsMenuScreen />
  // What the user may open can hang on a role in one project.
  if (levels.loading || levels.projectsPending) return null
  const { to, search } = lastSettingsEntry(userId, groups)
  return <Navigate to={to} search={search} replace />
}
