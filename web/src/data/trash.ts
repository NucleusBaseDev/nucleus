// Container trash (FR-20, FR-21): projects and workspaces
// in an organization's trash, organizations in the instance trash. Each
// change refetches what the organization shows, since a container takes
// everything inside it along.

import { queryOptions, useQuery, type QueryClient } from '@tanstack/react-query'
import type { ContainerKind, RestoredItem, TrashedItem, TrashedOrgsJSON, TrashJSON, WorkspaceTrashJSON } from './api.gen'
import { ApiError, command, getJSON } from './client'

export type { ContainerKind, TrashedContainer, TrashedItem, TrashedOrg } from './api.gen'

export const trashKeys = {
  org: (orgId: string) => ['trash', orgId] as const,
  instance: ['trash-orgs'] as const,
}

const getTrash = (orgId: string, signal?: AbortSignal) =>
  getJSON<TrashJSON>(`/api/v1/o/${encodeURIComponent(orgId)}/trash`, signal).then((r) => r.items)
const getTrashedOrgs = (signal?: AbortSignal) => getJSON<TrashedOrgsJSON>('/api/v1/trash/orgs', signal).then((r) => r.orgs)

const trashQuery = (orgId: string) =>
  queryOptions({ queryKey: trashKeys.org(orgId), queryFn: ({ signal }) => getTrash(orgId, signal), staleTime: 0 })

/** The organization's trashed projects and workspaces that the user administers. */
export const useTrash = (orgId: string) => useQuery(trashQuery(orgId))

/** The instance trash (root only). */
export function useTrashedOrgs(enabled: boolean) {
  return useQuery({ queryKey: trashKeys.instance, queryFn: ({ signal }) => getTrashedOrgs(signal), enabled, staleTime: 0 })
}

/** Refetches everything the organization shows, and the organization lists. */
async function refresh(qc: QueryClient, orgId?: string) {
  await Promise.all([
    qc.invalidateQueries({ queryKey: ['orgs'] }),
    qc.invalidateQueries({ queryKey: trashKeys.instance }),
    orgId ? qc.invalidateQueries({ predicate: (q) => q.queryKey.includes(orgId) }) : undefined,
  ])
}

/** history.TrashItem on a project or workspace. */
export async function trashContainer(qc: QueryClient, orgId: string, kind: ContainerKind, id: string) {
  await command('history.TrashItem', { orgId, itemKind: kind, itemId: id })
  await refresh(qc, orgId)
}

export async function restoreContainer(qc: QueryClient, orgId: string, kind: ContainerKind, id: string) {
  await command('history.RestoreItem', { orgId, itemKind: kind, itemId: id })
  await refresh(qc, orgId)
}

/** history.PurgeItem: permanent; the server takes it only from a signed-in browser session. */
export async function purgeContainer(qc: QueryClient, orgId: string, kind: ContainerKind, id: string) {
  await command('history.PurgeItem', { orgId, itemKind: kind, itemId: id })
  await refresh(qc, orgId)
}

export async function trashOrg(qc: QueryClient, orgId: string) {
  await command('org.TrashOrg', { orgId })
  await refresh(qc, orgId)
}

export async function restoreOrg(qc: QueryClient, orgId: string) {
  await command('org.RestoreOrg', { orgId })
  await refresh(qc, orgId)
}

export async function purgeOrg(qc: QueryClient, orgId: string) {
  await command('org.PurgeOrg', { orgId })
  await refresh(qc, orgId)
}

function workspaceTrashQuery(orgId: string, workspaceId: string) {
  const path = `/api/v1/o/${encodeURIComponent(orgId)}/w/${encodeURIComponent(workspaceId)}/trash`
  return queryOptions({
    queryKey: [...trashKeys.org(orgId), workspaceId],
    queryFn: ({ signal }) => getJSON<WorkspaceTrashJSON>(path, signal).then((r) => r.items),
    staleTime: 0,
  })
}

export const useWorkspaceTrash = (orgId: string, workspaceId: string) => useQuery(workspaceTrashQuery(orgId, workspaceId))

/** A trash the user can open: a workspace's, or the one in the settings of a level. */
export type TrashPlace = { trashOf: 'workspace' | 'org settings' | 'workspace settings'; id: string }

/**
 * The trash that holds what a link names, if the user may restore it there:
 * each trash lists only what they may. The link names an item the server
 * refused to read (`error`), or a `container`: a project by its key, or a
 * workspace by its id. Null when there is nothing to restore, undefined while
 * that is being read.
 */
export function useRestorableIn(orgId: string | undefined, error: unknown, container?: { kind: ContainerKind; id: string }): TrashPlace | null | undefined {
  const containers = useQuery({ ...trashQuery(orgId ?? ''), enabled: !!orgId && !!container, retry: false })
  const item = useTrashedItemPlace(orgId, error)
  if (!orgId || !container) return item
  if (containers.isError) return null
  if (!containers.data) return undefined
  const found = containers.data.find((t) => t.itemKind === container.kind && (t.keyPrefix || t.itemId) === container.id)
  if (!found) return null
  return found.itemKind === 'project' ? { trashOf: 'workspace settings', id: found.workspaceId } : { trashOf: 'org settings', id: orgId }
}

function useTrashedItemPlace(orgId: string | undefined, error: unknown): TrashPlace | null | undefined {
  const details = error instanceof ApiError && error.code === 'trashed' ? error.details : undefined
  const { workspaceId, trashUnitId } = (details ?? {}) as { workspaceId?: string; trashUnitId?: string }
  const trash = useQuery({ ...workspaceTrashQuery(orgId ?? '', workspaceId ?? ''), enabled: !!orgId && !!workspaceId, retry: false })
  if (!orgId || !workspaceId || trash.isError) return null
  if (!trash.data) return undefined
  return trash.data.some((item) => item.trashUnitId === trashUnitId) ? { trashOf: 'workspace', id: workspaceId } : null
}

/** Bind the action to the exact deletion displayed, including after a refetch. */
export async function changeTrashedItem(
  qc: QueryClient, orgId: string, workspaceId: string, item: TrashedItem, action: 'restore' | 'purge',
) {
  const { itemId, itemKind, trashUnitId } = item
  const name = action === 'restore' ? 'history.RestoreWorkspaceItem' : 'history.PurgeWorkspaceItem'
  const { result } = await command<TrashedItem | RestoredItem>(name, { orgId, workspaceId, itemId, itemKind, trashUnitId })
  await refresh(qc, orgId)
  return 'location' in result ? result.location : undefined
}
