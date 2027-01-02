import { useMemo, useState } from 'react'
import { actorName, RANGES, sinceOf } from '../../data/activity'
import type { ActivityEntryJSON, ActivityFilter } from '../../data/client'
import { useOrgProjects } from '../../data/issuesHooks'
import { useKbContext } from '../../data/kbContext'
import { useKbTree } from '../../data/kbHooks'
import { byName } from '../../data/nameOrder'
import type { Filter } from '../../ui/FilterMenu'

/** The filters as chosen, which the address of the screen holds. The time range is kept as its name, so the since moves with the clock. */
export type ActivityChoice = Omit<ActivityFilter, 'since' | 'until'> & { range?: string }
export type ActivityFilterKey = keyof ActivityChoice

const ACTIONS = [
  { value: 'create', name: 'Created' },
  { value: 'update', name: 'Updated' },
  { value: 'trash', name: 'Trashed' },
]

const WHO = [
  { value: 'agent', name: 'Agents only' },
  { value: 'user', name: 'People only' },
]

const KINDS = [
  { value: 'page', name: 'Pages' },
  { value: 'folder', name: 'Folders' },
  { value: 'project', name: 'Projects' },
  { value: 'issue', name: 'Issues' },
]

const TIMES = RANGES.filter((r) => r.value).map((r) => ({ value: r.value, name: r.name }))

/** The filters with values of their own. The others take an id or a name. */
const KNOWN: Partial<Record<ActivityFilterKey, { value: string }[]>> = { actorKind: WHO, action: ACTIONS, itemKind: KINDS, range: TIMES }
const KEYS: ActivityFilterKey[] = ['actorKind', 'actorId', 'client', 'action', 'itemKind', 'projectId', 'folderId', 'range']

/** Reads the filters from an address; what is no filter is dropped. */
export function validateActivitySearch(s: Record<string, unknown>): ActivityChoice {
  const on = KEYS.flatMap((key) => {
    const value = s[key]
    const ok = typeof value === 'string' && value !== '' && (KNOWN[key]?.some((o) => o.value === value) ?? true)
    return ok ? [[key, value]] : []
  })
  return Object.fromEntries(on) as ActivityChoice // Each value was checked against its key.
}

/** The choice with this value taken, or taken off when it was on. */
export const toggled = (choice: ActivityChoice, key: ActivityFilterKey, value: string) =>
  validateActivitySearch({ ...choice, [key]: choice[key] === value ? undefined : value })

/** What the server is asked for. The range counts from when the choice was made: one query per choice, not per render. */
export function useServerFilter(choice: ActivityChoice): ActivityFilter {
  return useMemo(() => {
    const { range, ...rest } = choice
    const since = range && sinceOf(range)
    return { ...rest, ...(since ? { since } : {}) }
  }, [choice])
}

/** The filters with their choices. One with nothing to choose is left out. */
export function useFilters(choice: ActivityChoice, entries: ActivityEntryJSON[]): Filter<ActivityFilterKey>[] {
  const { orgId, org, ws } = useKbContext()
  // People and clients are those seen so far, so that the others stay to choose while one is on.
  const [seen] = useState(() => ({ actors: new Map<string, string>(), clients: new Set<string>() }))
  for (const e of entries) {
    seen.actors.set(e.actorId, actorName(e))
    if (e.client) seen.clients.add(e.client)
  }
  if (choice.client) seen.clients.add(choice.client)
  const { projects } = useOrgProjects(orgId, org.workspaces)
  const { model } = useKbTree(orgId, ws.kbEnabled ? ws.id : undefined)
  const folders = model ? [...model.folders.values()].filter((f) => f.id !== model.homeId).sort(byName) : []
  const options = (key: ActivityFilterKey) => {
    switch (key) {
      case 'actorId':
        return [...seen.actors].map(([value, name]) => ({ value, name })).sort((a, b) => a.name.localeCompare(b.name))
      case 'client':
        return [...seen.clients].sort().map((c) => ({ value: c, name: c }))
      case 'projectId':
        return projects.filter((p) => p.workspaceId === ws.id).map((p) => ({ value: p.id, name: p.name }))
      case 'folderId':
        return folders.map((f) => ({ value: f.id, name: model?.path(f.id).join(' / ') ?? f.name }))
      default:
        return KNOWN[key] as { value: string; name: string }[]
    }
  }
  return KEYS.map((key) => ({ key, name: NAMES[key], options: options(key), chosen: choice[key] ? [choice[key]] : [] }))
    .filter((f) => f.options.length || f.chosen.length)
}

const NAMES: Record<ActivityFilterKey, string> = {
  actorKind: 'Who', actorId: 'Actor', client: 'Client', action: 'Action', itemKind: 'Item type', projectId: 'Project', folderId: 'Folder', range: 'Time',
}
