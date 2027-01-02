// The screens of the settings area and who may open each: one list for its
// side menu, the command palette and the way in (EXPERIENCE Settings area).

import { administersAny, atLeast, editsIn, roleFor } from './access'
import type { OrgDetail, SessionUser } from './api.gen'
import type { AccessJSON } from './client'
import { settingsFrom, type SettingsSearch } from './settings'

export type SettingsEntry = {
  to:
    | '/settings/password' | '/settings/tokens' | '/settings/appearance' | '/settings/accessibility'
    | '/settings/general' | '/settings/theme' | '/settings/projects' | '/settings/statuses' | '/settings/members' | '/settings/trash'
    | '/settings/organizations' | '/settings/users' | '/settings/backups' | '/settings/audit'
  label: string
  search: SettingsSearch
}

export type SettingsGroup = { label: 'You' | 'Workspace' | 'Instance'; entries: SettingsEntry[] }

/**
 * The entries by group, with only what the user may use; the screens check that
 * themselves too. `here` is what the settings are about, and stays in every
 * entry's address.
 */
export function settingsGroups({ user, org, access, projects, here }: {
  user: SessionUser | undefined
  org: OrgDetail | undefined
  access: AccessJSON | undefined
  /** The projects known so far. */
  projects: { id: string; workspaceId: string }[]
  here: SettingsSearch
}): SettingsGroup[] {
  const root = !!user?.root
  const workspaces = org?.workspaces ?? []
  const project = here.level === 'project' ? projects.find((p) => p.id === here.id) : undefined
  const workspace = workspaces.find((w) => w.id === (here.level === 'workspace' ? here.id : project?.workspaceId))
  const reads = (scope: Parameters<typeof roleFor>[1]) => root || atLeast(roleFor(access, scope), 'read_only')
  const readsHere = here.level === 'instance' ? root
    : here.level === 'project' ? !!project && reads({ workspaceId: project.workspaceId, projectId: project.id })
      : here.level === 'workspace' ? !!workspace && reads({ workspaceId: workspace.id })
        : !!here.level && !!org && reads({})
  const readsLevels = root || (!!org && (reads({}) || workspaces.some((w) => reads({ workspaceId: w.id }))
    || projects.some((p) => reads({ workspaceId: p.workspaceId, projectId: p.id }))))
  const trashIn = (w: OrgDetail['workspaces'][number]) => root || editsIn(access, w, projects)
  // An organization has a trash for its admins only: anyone else goes to the first workspace whose trash they can open.
  const ownTrash = here.level === 'project' || here.level === 'workspace' ? !!workspace && trashIn(workspace)
    : !!here.level && !!org && (root || atLeast(roleFor(access, {}), 'admin'))
  const otherTrash = workspace ? undefined : workspaces.find(trashIn)
  // A level the user can't open would only say so; without it, the nearest one they can opens.
  const level: SettingsSearch = readsHere ? here : here.org ? { org: here.org } : {}
  const shown = (entries: [may: boolean, to: SettingsEntry['to'], label: string, search: SettingsSearch][]) =>
    entries.filter(([may]) => may).map(([, to, label, search]) => ({ to, label, search }))
  const groups: SettingsGroup[] = [
    {
      label: 'You',
      entries: shown([
        [true, '/settings/password', 'Password', here],
        [true, '/settings/tokens', 'Access tokens', here],
        [true, '/settings/appearance', 'Appearance', here],
        [true, '/settings/accessibility', 'Accessibility', here],
      ]),
    },
    {
      label: 'Workspace',
      entries: shown([
        [!!org || root, '/settings/general', 'General', level],
        [readsLevels, '/settings/theme', 'Theme', level],
        [!!org && readsLevels, '/settings/projects', 'Projects', level],
        [readsLevels, '/settings/statuses', 'Statuses and types', level],
        [!!org && (root || administersAny(access)), '/settings/members', 'Members', here],
        [ownTrash || !!otherTrash, '/settings/trash', 'Trash', ownTrash || !org || !otherTrash ? here : settingsFrom(org.id, otherTrash.id)],
      ]),
    },
    {
      label: 'Instance',
      entries: shown([
        [root || !!user?.createsOrgs, '/settings/organizations', 'Organizations', here],
        [root || !!user?.managesUsers, '/settings/users', 'Users', here],
        [root, '/settings/backups', 'Backups', here],
        [root, '/settings/audit', 'Audit log', here],
      ]),
    },
  ]
  return groups.filter((g) => g.entries.length > 0)
}

const lastKey = (userId: string) => `nucleus.settings.last.${userId}`

/** The screen that Settings opens next time; only its address, never what it was about. */
export function rememberSettingsEntry(userId: string, path: string) {
  try {
    localStorage.setItem(lastKey(userId), path)
  } catch {
    // No storage: Settings opens at its first screen.
  }
}

/** The screen opened last if the user may use it, else General where there is a level to see, else Password. */
export function lastSettingsEntry(userId: string, groups: SettingsGroup[]): SettingsEntry {
  const entries = groups.flatMap((g) => g.entries)
  let last: string | null = null
  try {
    last = localStorage.getItem(lastKey(userId))
  } catch {
    // As above.
  }
  const first = entries.some((e) => e.to === '/settings/theme') ? '/settings/general' : '/settings/password'
  return entries.find((e) => e.to === last) ?? entries.find((e) => e.to === first) ?? entries[0]
}
