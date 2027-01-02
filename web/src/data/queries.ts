import { QueryClient, queryOptions, useQuery } from '@tanstack/react-query'
import type { CreateOrgResult, OrgMode } from './api.gen'
import {
  ApiError,
  command,
  getOrg,
  getOrgs,
  getSession,
  health,
  newId,
  setCommandRefusedListener,
  setCsrfToken,
  type Session,
  type SessionUser,
} from './client'
import { kbFor } from './kb'

export function createQueryClient() {
  const qc = new QueryClient({
    defaultOptions: { queries: { retry: 1, refetchOnWindowFocus: false } },
  })
  // A refused command may mean a revoked or changed role: read access again.
  setCommandRefusedListener((orgId) => void qc.invalidateQueries({ queryKey: ['access', orgId] }))
  return qc
}

export function useHealth() {
  return useQuery({ queryKey: ['health'], queryFn: ({ signal }) => health(signal) })
}

// ---- session ----------------------------------------------------------------

export const sessionQuery = queryOptions({
  queryKey: ['session'],
  queryFn: ({ signal }) => getSession(signal),
  staleTime: 30_000,
  retry: false,
})

export const useSession = () => useQuery(sessionQuery)

export const orgsQuery = queryOptions({
  queryKey: ['orgs'],
  queryFn: ({ signal }) => getOrgs(signal),
  staleTime: 30_000,
})

export const useOrgs = () => useQuery(orgsQuery)

// Not found and no access are answers, not failures: no retry.
const retryUnlessRefused = (n: number, err: unknown) => !(err instanceof ApiError && err.status >= 400 && err.status < 500) && n < 1

export const orgQuery = (id: string) =>
  queryOptions({ queryKey: ['org', id], queryFn: ({ signal }) => getOrg(id, signal), enabled: !!id, staleTime: 30_000, retry: retryUnlessRefused })

export const useOrg = (id: string) => useQuery(orgQuery(id))

function signedIn(qc: QueryClient, s: Session | undefined): SessionUser {
  const session: Session = { setupRequired: false, user: s?.user, csrfToken: s?.csrfToken }
  // Cancel older reads before replacing session state.
  void qc.cancelQueries({ queryKey: sessionQuery.queryKey, exact: true })
  // Nothing cached for a previous user survives a sign-in.
  qc.removeQueries({ predicate: (query) => query.queryKey[0] !== 'session' })
  qc.setQueryData(sessionQuery.queryKey, session)
  return s!.user!
}

/**
 * The session is gone (expired or revoked): forget everything cached and
 * stop sending. The outbox is kept, so the same user's unsaved writes go
 * out after signing in again.
 */
export function forgetSession(qc: QueryClient) {
  void qc.cancelQueries({ queryKey: sessionQuery.queryKey, exact: true })
  setCsrfToken(undefined)
  kbFor(qc).queue.pause()
  qc.removeQueries({ predicate: (query) => query.queryKey[0] !== 'session' })
  qc.setQueryData(sessionQuery.queryKey, { setupRequired: false })
}

// ---- commands ---------------------------------------------------------------

/** org.SignIn. Rejects with ApiError `unauthenticated` or `rate_limited`. */
export async function signIn(qc: QueryClient, username: string, password: string) {
  const res = await command('org.SignIn', { username, password })
  return signedIn(qc, res.session)
}

/** org.SetupRoot: claims root with the setup token and signs root in. */
export async function setupRoot(qc: QueryClient, token: string, password: string) {
  const res = await command('org.SetupRoot', { token, password })
  return signedIn(qc, res.session)
}

/** org.SignOut. Clears every cached query and the outbox (AD-16) once the server agreed; on failure nothing changes. */
export async function signOut(qc: QueryClient) {
  const userId = qc.getQueryData(sessionQuery.queryKey)?.user?.id
  await command('org.SignOut', {})
  const safe = await kbFor(qc).clear(userId)
  forgetSession(qc)
  // After forgetSession, which empties the cache; the sign-in screen shows it.
  if (!safe) qc.setQueryData(LOCAL_DATA_LEFT, true)
}

/** Set when a sign-out could not clear this browser's unsent edits. */
export const LOCAL_DATA_LEFT = ['localDataLeft'] as const

/** org.CreateOrg with a client-generated org id; pass the same id to retry. */
export async function createOrg(qc: QueryClient, name: string, orgId: string = newId()) {
  const { result } = await command<CreateOrgResult>('org.CreateOrg', { orgId, name })
  qc.setQueryData(orgQuery(result.orgId).queryKey, {
    id: result.orgId,
    name: result.name,
    mode: result.mode,
    workspaces: result.workspaces,
    rootAccess: false,
  })
  // The result doesn't say whether root has access: read it before Settings shows it.
  void qc.invalidateQueries({ queryKey: orgQuery(result.orgId).queryKey })
  await qc.invalidateQueries({ queryKey: ['orgs'] })
  // A creator other than root now administers the organization: what they
  // may manage (Users, Members) comes from the session and their access.
  if (!qc.getQueryData(sessionQuery.queryKey)?.user?.root) {
    void qc.invalidateQueries({ queryKey: sessionQuery.queryKey })
    void qc.invalidateQueries({ queryKey: ['access', result.orgId] })
  }
  return result
}

/** org.SetOrgMode: FR-6's "Just me" (solo) or "A team" (team). */
export async function setOrgMode(qc: QueryClient, orgId: string, mode: OrgMode) {
  await command('org.SetOrgMode', { orgId, mode })
  await qc.invalidateQueries({ queryKey: ['org', orgId] })
}
