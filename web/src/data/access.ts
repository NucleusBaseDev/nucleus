// Roles and grants (FR-8, FR-10). The server refuses what a role does not
// allow; the client reads the same roles to hide controls a user cannot use
// (EXPERIENCE: edit affordances absent rather than disabled for read-only).

import { queryOptions, useQuery, type QueryClient } from '@tanstack/react-query'
import type { CreatedUser, PasswordChanged, UserActive } from './api.gen'
import { ApiError, command, getAccess, getMembers, getUsers, newId, type AccessJSON, type ResourceKind, type Role } from './client'
import { useOrg, useSession } from './queries'

const rank: Record<Role, number> = { none: 0, read_only: 1, editor: 2, admin: 3 }

export const atLeast = (role: Role, min: Role) => rank[role] >= rank[min]

/** Where an item lives: its workspace, and the KB or project inside it. */
export type Scope = { workspaceId?: string; kbId?: string; projectId?: string }

/** The highest of the organization role and the grants on the scope's containers. */
export function roleFor(access: AccessJSON | undefined, scope: Scope): Role {
  if (!access) return 'none'
  let best: Role = access.role
  for (const g of access.grants) {
    const hit =
      (g.resourceKind === 'workspace' && g.resourceId === scope.workspaceId) ||
      (g.resourceKind === 'kb' && g.resourceId === scope.kbId) ||
      (g.resourceKind === 'project' && g.resourceId === scope.projectId)
    if (hit && rank[g.role] > rank[best]) best = g.role
  }
  return best
}

/** Whether the user administers the organization or something in it: who opens Members. */
export const administersAny = (access: AccessJSON | undefined) =>
  !!access && (atLeast(access.role, 'admin') || access.grants.some((g) => g.role === 'admin'))

/** Whether the user edits something in the workspace: who opens its trash. */
export function editsIn(access: AccessJSON | undefined, ws: { id: string; kbId?: string }, projects: { id: string; workspaceId: string }[]) {
  const edits = (scope: Scope) => atLeast(roleFor(access, scope), 'editor')
  return edits({ workspaceId: ws.id, kbId: ws.kbId }) || projects.some((p) => p.workspaceId === ws.id && edits({ projectId: p.id }))
}

const retryUnlessRefused = (n: number, err: unknown) => !(err instanceof ApiError && err.status >= 400 && err.status < 500) && n < 1

export const accessQuery = (orgId: string) =>
  queryOptions({ queryKey: ['access', orgId], queryFn: ({ signal }) => getAccess(orgId, signal), staleTime: 30_000, retry: retryUnlessRefused })

export const useAccess = (orgId: string | undefined) => useQuery({ ...accessQuery(orgId ?? ''), enabled: !!orgId })

/**
 * The signed-in user's role on the scope, and whether it is known yet. Root
 * is Admin everywhere. While the access query loads, the role is unknown, not
 * `none`; when it fails, the server stays the judge of every command.
 */
export type RoleState = { role: Role; status: 'ready' | 'loading' | 'error' }

export function useRoleState(orgId: string | undefined, scope: Scope): RoleState {
  const root = !!useSession().data?.user?.root
  const access = useAccess(root ? undefined : orgId)
  if (root) return { role: 'admin', status: 'ready' }
  if (!orgId) return { role: 'none', status: 'ready' }
  if (access.data) return { role: roleFor(access.data, scope), status: 'ready' }
  if (access.isError) return { role: 'none', status: 'error' }
  return { role: 'none', status: 'loading' }
}

/**
 * Whether the signed-in user holds at least `min` on the scope (FR-10), or
 * undefined while that is not known yet. A failed access read answers true:
 * the control stays, and the server refuses what the role does not allow.
 */
export function canFrom(state: RoleState, min: Role): boolean | undefined {
  if (state.status === 'loading') return undefined
  if (state.status === 'error') return true
  return atLeast(state.role, min)
}

/** useCan, undecided (undefined) until the access read resolves. */
export function useCanDecided(orgId: string | undefined, scope: Scope, min: Role = 'editor'): boolean | undefined {
  return canFrom(useRoleState(orgId, scope), min)
}

/** Whether to show a control that needs `min` on the scope: hidden until access resolves. */
export function useCan(orgId: string | undefined, scope: Scope, min: Role = 'editor'): boolean {
  return useCanDecided(orgId, scope, min) ?? false
}

/**
 * Whether the user may edit the pages of a workspace (Editor on its KB):
 * for controls that change a page from elsewhere, such as an issue's links.
 * Like canFrom: undefined while access or the organization (which names the
 * workspace's KB) loads, true when access failed (the server judges).
 */
export function usePageEditor(orgId: string): (workspaceId: string) => boolean | undefined {
  const root = !!useSession().data?.user?.root
  const access = useAccess(root ? undefined : orgId)
  const org = useOrg(orgId)
  return (workspaceId: string) => {
    if (root || access.isError) return true
    if (!access.data) return undefined
    const ws = org.data?.workspaces.find((w) => w.id === workspaceId)
    const can = atLeast(roleFor(access.data, { workspaceId, kbId: ws?.kbId }), 'editor')
    if (!can && !org.data) return undefined
    return can
  }
}

// ---- users and members -------------------------------------------------------

export const usersQuery = queryOptions({ queryKey: ['users'], queryFn: ({ signal }) => getUsers(signal), staleTime: 30_000, retry: retryUnlessRefused })

export const useUsers = (enabled = true) => useQuery({ ...usersQuery, enabled })

export const membersQuery = (orgId: string, kind: ResourceKind, id: string) =>
  queryOptions({
    queryKey: ['members', orgId, kind, id],
    queryFn: ({ signal }) => getMembers(orgId, kind, id, signal),
    staleTime: 10_000,
    retry: retryUnlessRefused,
  })

export const useMembers = (orgId: string, kind: ResourceKind, id: string) => useQuery(membersQuery(orgId, kind, id))

/** org.CreateUser with a client-generated user id; pass the same id to retry. */
export async function createUser(qc: QueryClient, username: string, password: string, userId: string = newId()) {
  try {
    const { result } = await command<CreatedUser>('org.CreateUser', { userId, username, password })
    return result
  } finally {
    void qc.invalidateQueries({ queryKey: usersQuery.queryKey })
  }
}

/** org.ResetPassword: sets another user's password and ends all their sessions (FR-9). */
export async function resetPassword(userId: string, password: string) {
  const { result } = await command<PasswordChanged>('org.ResetPassword', { userId, password })
  return result
}

/**
 * org.SetUserActive: deactivates another user (their sessions and access tokens end for good) or
 * activates them again (FR-9). Projects offer and name them differently afterwards, so those are read again.
 */
export async function setUserActive(qc: QueryClient, userId: string, active: boolean) {
  try {
    const { result } = await command<UserActive>('org.SetUserActive', { userId, active })
    return result
  } finally {
    for (const area of ['members', 'issues']) void qc.invalidateQueries({ queryKey: [area] })
    await qc.invalidateQueries({ queryKey: usersQuery.queryKey })
  }
}

/** org.ChangePassword: your own password; your other sessions end, this one stays (FR-9). */
export async function changePassword(currentPassword: string, password: string) {
  const { result } = await command<PasswordChanged>('org.ChangePassword', { currentPassword, password })
  return result
}

/** org.SetOrgCreator: root grants or revokes the create-organization permission (FR-11). */
export async function setOrgCreator(qc: QueryClient, userId: string, allowed: boolean) {
  try {
    await command('org.SetOrgCreator', { userId, allowed })
  } finally {
    void qc.invalidateQueries({ queryKey: usersQuery.queryKey })
  }
}

/** UI copy for a refused password change or reset. */
export function passwordErrorCopy(err: unknown): string {
  if (err instanceof ApiError) {
    const reason = err.details?.reason
    if (reason === 'current_password') return 'That isn’t your current password.'
    if (err.code === 'rate_limited') {
      const s = Number(err.details?.retryAfterSeconds)
      const min = Number.isFinite(s) && s > 0 ? Math.ceil(s / 60) : 15
      return `Too many tries. Try again in ${min} minute${min === 1 ? '' : 's'}.`
    }
  }
  return accountErrorCopy(err)
}

/** org.GrantRole: replaces the user's role on that resource. */
export async function grantRole(qc: QueryClient, orgId: string, userId: string, kind: ResourceKind, resourceId: string, role: Role) {
  try {
    await command('org.GrantRole', { orgId, userId, resourceKind: kind, resourceId: kind === 'org' ? orgId : resourceId, role })
  } finally {
    await qc.invalidateQueries({ queryKey: ['members', orgId] })
    void qc.invalidateQueries({ queryKey: ['access', orgId] })
  }
}

/** org.RevokeRole: applies on the user's next request. */
export async function revokeRole(qc: QueryClient, orgId: string, userId: string, kind: ResourceKind, resourceId: string) {
  try {
    await command('org.RevokeRole', { orgId, userId, resourceKind: kind, resourceId: kind === 'org' ? orgId : resourceId })
  } finally {
    await qc.invalidateQueries({ queryKey: ['members', orgId] })
    void qc.invalidateQueries({ queryKey: ['access', orgId] })
  }
}

/** UI copy for a refused account or member command. */
export function accountErrorCopy(err: unknown): string {
  if (err instanceof ApiError) {
    const reason = err.details?.reason
    if (reason === 'username_taken') return 'That username is taken.'
    if (reason === 'username_chars') return 'Use only letters, digits, “.”, “_” and “-”.'
    if (reason === 'username_empty') return 'Enter a username.'
    if (reason === 'username_long') return 'Usernames are at most 40 characters.'
    if (reason === 'password_short' || reason === 'password_long' || reason === 'password') return 'Passwords need at least 12 characters.'
    if (err.code === 'forbidden') return 'You can’t do that here.'
    if (err.code === 'not_found') return 'Not found or no access.'
    if (err.code === 'unavailable') return 'Couldn’t reach the server. Try again.'
  }
  return 'Something went wrong. Try again.'
}
