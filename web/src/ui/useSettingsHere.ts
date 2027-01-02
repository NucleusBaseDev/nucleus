import { useRouterState } from '@tanstack/react-router'
import { useOrgProjects } from '../data/issuesHooks'
import { useOrg } from '../data/queries'
import { settingsFrom, validateSettingsSearch, type SettingsSearch } from '../data/settings'
import { useCurrentPrefix } from './currentProject'

const NO_WORKSPACES: never[] = []

/** Whether the settings area is open. */
export const useInSettings = () => useRouterState({ select: (s) => /^\/settings(\/|$)/.test(s.location.pathname) })

/**
 * What Settings is about when it opens from here (EXPERIENCE Settings level
 * path): the open project, else the workspace; inside the settings area, what
 * it is about already.
 */
export function useSettingsHere(orgId: string, workspaceId: string | undefined): { here: SettingsSearch; projects: { id: string; workspaceId: string }[] } {
  const inside = useInSettings()
  const search = useRouterState({ select: (s) => s.location.search })
  const workspaces = useOrg(orgId).data?.workspaces ?? NO_WORKSPACES
  const { projects } = useOrgProjects(orgId, workspaces)
  const prefix = useCurrentPrefix()
  if (inside) return { here: { org: orgId || undefined, ...validateSettingsSearch(search) }, projects }
  const project = prefix ? projects.find((p) => p.keyPrefix === prefix && p.workspaceId === workspaceId) : undefined
  if (project) return { here: { org: orgId, level: 'project', id: project.id }, projects }
  return { here: orgId && workspaceId ? settingsFrom(orgId, workspaceId) : {}, projects }
}
