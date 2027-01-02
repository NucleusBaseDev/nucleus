import { useQueryClient } from '@tanstack/react-query'
import { useNavigate, useRouterState } from '@tanstack/react-router'
import { createContext, useContext } from 'react'
import { accessQuery, atLeast, roleFor } from '../../data/access'
import type { OrgSummary } from '../../data/api.gen'
import { useSession } from '../../data/queries'
import { validateSettingsSearch, type SettingsSearch } from '../../data/settings'
import { settingsGroups } from '../../data/settingsEntries'
import { requestHeadingFocus } from '../../ui/focus'
import type { LevelChoice, SettingLevels } from './useSettingLevels'

declare module '@tanstack/react-router' {
  interface HistoryState {
    /** The phone's settings menu is right behind this entry in the history, under this key: Back goes to it. */
    settingsMenu?: string
  }
}

/** What the open address of the settings area is about; every settings screen reads it here. */
export type SettingsPlace = {
  /** The organization in the address, else the first one. */
  orgId?: string
  orgs: OrgSummary[]
  search: SettingsSearch
  levels: SettingLevels
}

export const SettingsPlaceContext = createContext<SettingsPlace | null>(null)

export function useSettingsPlace() {
  const place = useContext(SettingsPlaceContext)
  if (!place) throw new Error('outside the settings area')
  return place
}

/** The area's entries by group, with only what the user may use here. */
export function useSettingsGroups() {
  const user = useSession().data?.user
  const { orgId, search, levels: { org, access, projects } } = useSettingsPlace()
  return settingsGroups({ user, org, access, projects, here: { ...search, org: orgId } })
}

export const levelSearch = (orgId: string | undefined, c: LevelChoice): SettingsSearch => ({
  org: orgId,
  level: c.level,
  ...(c.id && c.level !== 'org' ? { id: c.id } : {}),
})

/** What every move inside the settings area does: it takes the place of the open screen in the history, so Back leaves Settings. */
export const insideSettings = { replace: true, state: true } as const

// What the settings are about, as last chosen on a screen that the phone's menu
// opened, by the menu's key in the history: the menu behind it follows.
const MENU = 'nucleus.settings.menu'

/** Only the menu that is right behind is ever asked for, so the last one is enough. */
export function keepForMenu(key: string, search: SettingsSearch) {
  try {
    sessionStorage.setItem(MENU, JSON.stringify({ key, search }))
  } catch {
    // The menu stays as it was opened.
  }
}

/** What was chosen after the menu with this key opened a screen; undefined when that says nothing new. */
export function keptForMenu(key: string | undefined, now: SettingsSearch): SettingsSearch | undefined {
  try {
    const kept = JSON.parse(sessionStorage.getItem(MENU) ?? 'null') as { key?: unknown; search?: Record<string, unknown> } | null
    if (!key || !kept || kept.key !== key) return undefined
    const search = validateSettingsSearch(kept.search ?? {})
    return search.org === now.org && search.level === now.level && search.id === now.id ? undefined : search
  } catch {
    return undefined
  }
}

/** Opens the same screen at another level. */
export function useOpenLevel() {
  const { orgId, levels } = useSettingsPlace()
  const navigate = useNavigate()
  const qc = useQueryClient()
  const path = useRouterState({ select: (s) => s.location.pathname })
  const openLevel = (c: LevelChoice) => void navigate({ to: path, search: levelSearch(orgId, c), ...insideSettings })
  /** Another organization opens at its own level, or at the nearest one below that the user can see.
   * It gets a history entry: with nothing to see there, Back is the way out. */
  const openOrg = async (next: string, to = path) => {
    const atOrg = levels.root || await qc.fetchQuery(accessQuery(next)).then((a) => atLeast(roleFor(a, {}), 'read_only'), () => false)
    // The screen loads again, without the button that was pressed.
    requestHeadingFocus()
    void navigate({ to, search: { org: next, ...(atOrg ? { level: 'org' as const } : {}) } })
  }
  return { openLevel, openOrg }
}
