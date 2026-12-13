// Container trash (FR-20, FR-21; BEN-39, FEN-59): projects and workspaces
// in an organization's trash, organizations in the instance trash. Each
// change refetches what the organization shows, since a container takes
// everything inside it along.

import { useQuery, type QueryClient } from '@tanstack/react-query'
import { command, getJSON } from './client'

export type ContainerKind = 'project' | 'workspace'

export type TrashedContainer = {
  itemKind: ContainerKind
  itemId: string
  name: string
  keyPrefix?: string
  workspaceId: string
  issues: number
  pages: number
  projects: number
  trashedBy: string
  actorLabel: string
  trashedAt: string
}

export type TrashedOrg = {
  orgId: string
  name: string
  trashedBy: string
  trashedLabel: string
  trashedAt: string
}

export const trashKeys = {
  org: (orgId: string) => ['trash', orgId] as const,
  instance: ['trash-orgs'] as const,
}

const getTrash = (orgId: string, signal?: AbortSignal) =>
  getJSON<{ items: TrashedContainer[] }>(`/api/v1/o/${encodeURIComponent(orgId)}/trash`, signal).then((r) => r.items)
const getTrashedOrgs = (signal?: AbortSignal) => getJSON<{ orgs: TrashedOrg[] }>('/api/v1/trash/orgs', signal).then((r) => r.orgs)

/** The organization's trashed projects and workspaces that the user administers. */
export function useTrash(orgId: string) {
  return useQuery({ queryKey: trashKeys.org(orgId), queryFn: ({ signal }) => getTrash(orgId, signal), staleTime: 0 })
}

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

export type TrashedItem = {
  trashUnitId: string
  itemKind: 'folder' | 'page' | 'issue'
  itemId: string
  name: string
  location: string
  parentTrashed: boolean
  actorLabel: string
  trashedAt: string
  canPurge: boolean
}

export function useWorkspaceTrash(orgId: string, workspaceId: string) {
  const path = `/api/v1/o/${encodeURIComponent(orgId)}/w/${encodeURIComponent(workspaceId)}/trash`
  return useQuery({
    queryKey: [...trashKeys.org(orgId), workspaceId],
    queryFn: ({ signal }) => getJSON<{ items: TrashedItem[] }>(path, signal).then((r) => r.items),
    staleTime: 0,
  })
}

/** Bind the action to the exact deletion displayed, including after a refetch. */
export async function changeTrashedItem(
  qc: QueryClient, orgId: string, workspaceId: string, item: TrashedItem, action: 'restore' | 'purge',
) {
  const { itemId, itemKind, trashUnitId } = item
  const name = action === 'restore' ? 'history.RestoreWorkspaceItem' : 'history.PurgeWorkspaceItem'
  const { result } = await command<{ location?: string }>(name, { orgId, workspaceId, itemId, itemKind, trashUnitId })
  await refresh(qc, orgId)
  return result.location
}
