import { useQueries } from '@tanstack/react-query'
import { atLeast, roleFor, useAccess } from '../../data/access'
import { getProjects, isNotFound } from '../../data/client'
import { useOrg, useSession } from '../../data/queries'
import type { SettingLevel, SettingsAt } from '../../data/settings'

/** One level whose settings the user can open. `detail` is a project's key. */
export type LevelChoice = { level: SettingLevel; id: string; name: string; detail?: string; at: SettingsAt }

export const choiceKey = (c: { level: SettingLevel; id: string }) => `${c.level}:${c.id}`

export type SettingLevels = ReturnType<typeof useSettingLevels>

/** Every project of a workspace the user can see, following the cursor page by page. */
async function allProjects(orgId: string, workspaceId: string, signal: AbortSignal) {
  const out: Awaited<ReturnType<typeof getProjects>>['projects'] = []
  let cursor: string | undefined
  do {
    const page = await getProjects(orgId, workspaceId, cursor, signal)
    out.push(...page.projects)
    cursor = page.nextCursor
  } while (cursor)
  return { projects: out }
}

/** The levels the user can open in this organization (and the instance, for root), and the one that is open. */
export function useSettingLevels(orgId?: string, level?: SettingLevel, id?: string) {
  const root = !!useSession().data?.user?.root
  const org = useOrg(orgId ?? '')
  const access = useAccess(root || !orgId ? undefined : orgId)
  const workspaces = org.data?.workspaces ?? []
  const projectLists = useQueries({
    queries: workspaces.map((w) => ({
      queryKey: ['members-projects', orgId, w.id],
      queryFn: ({ signal }: { signal: AbortSignal }) => allProjects(orgId!, w.id, signal),
      enabled: !!orgId,
      staleTime: 30_000,
    })),
  })

  const choices: LevelChoice[] = []
  const reads = (scope: Parameters<typeof roleFor>[1]) => root || atLeast(roleFor(access.data, scope), 'read_only')
  if (root) choices.push({ level: 'instance', id: '', name: 'Instance', at: {} })
  if (org.data && orgId) {
    if (reads({})) choices.push({ level: 'org', id: orgId, name: org.data.name, at: { orgId } })
    workspaces.forEach((w, i) => {
      if (reads({ workspaceId: w.id })) choices.push({ level: 'workspace', id: w.id, name: w.name, at: { orgId, workspaceId: w.id } })
      for (const p of projectLists[i]?.data?.projects ?? []) {
        if (reads({ workspaceId: w.id, projectId: p.id }))
          choices.push({ level: 'project', id: p.id, name: p.name, detail: p.keyPrefix, at: { orgId, workspaceId: w.id, projectId: p.id } })
      }
    })
  }
  // Opens scoped to where the user came from, else the nearest level they can see.
  const wanted = level ? choiceKey({ level, id: id ?? (level === 'org' ? orgId ?? '' : '') }) : undefined
  const chosen = wanted
    ? choices.find((c) => choiceKey(c) === wanted)
    : choices.find((c) => c.level === 'workspace') ?? choices[0]
  // A project may be the only level there is, so wait for the projects before saying there is none.
  const loading = !!orgId && (org.isPending || (!root && access.isPending) ||
    (!chosen && (level === 'project' || choices.length === 0) && projectLists.some((q) => q.isPending)))
  // A read that failed for another reason than "not for you" may work again.
  // Without its organization, root would see the instance's settings under a link that names another level.
  const needed = [...(org.data || level === 'instance' ? [] : [org]), ...(chosen ? [] : [access, ...projectLists])]
  const unread = orgId ? needed.filter((q) => q.isError && !isNotFound(q.error)) : []
  const missing = !loading && !unread.length && ((!!orgId && isNotFound(org.error)) || (!chosen && (!!wanted || isNotFound(access.error))))
  const retry = unread.length ? () => unread.forEach((q) => void q.refetch()) : undefined
  const projects = workspaces.flatMap((w, i) => (projectLists[i]?.data?.projects ?? []).map((p) => ({ id: p.id, workspaceId: w.id })))
  const projectsPending = !!orgId && projectLists.some((q) => q.isPending)
  // A workspace whose projects couldn't be read isn't one without projects.
  const projectsUnread = workspaces.flatMap((w, i) => {
    const q = projectLists[i]
    return q?.isError && !q.data && !isNotFound(q.error) ? [{ workspaceId: w.id, refetch: () => void q.refetch() }] : []
  })
  return { root, org: org.data, access: access.data, projects, projectsPending, projectsUnread, choices, chosen, loading, missing, retry }
}
