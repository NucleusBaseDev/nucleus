import { useQueries, useQueryClient } from '@tanstack/react-query'
import { useId, useRef, useState, type FormEvent } from 'react'
import { accountErrorCopy, atLeast, grantRole, revokeRole, roleFor, useAccess, useMembers, useUsers } from '../../data/access'
import { getProjects, type MemberJSON, type ResourceKind, type Role, isNotFound } from '../../data/client'
import { useOrg, useSession } from '../../data/queries'
import { Button } from '../../ui/Button'
import { announce } from '../../ui/announce'
import { useHeadingFocus } from '../../ui/focus'
import { NotFound } from '../../ui/NotFound'
import { Select } from '../../ui/Select'
import { NotLoaded } from './NotLoaded'
import { useScreenTitle } from '../../ui/screenTitle'
import settingsScreen from './settingsScreen.module.css'
import accountList from './accountList.module.css'
import field from '../../ui/field.module.css'
import hint from '../../ui/hint.module.css'
import srOnly from '../../ui/srOnly.module.css'
import styles from './MembersScreen.module.css'

const roleName: Record<Role, string> = { none: 'No access', read_only: 'Read-only', editor: 'Editor', admin: 'Admin' }
const grantable: Role[] = ['read_only', 'editor', 'admin']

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

/** A level a role can be granted on: the organization, a workspace, its knowledge base or a project. */
type Level = { kind: ResourceKind; id: string; label: string; role: Role }

/**
 * Members (EXPERIENCE Members; FR-8, FR-10, FR-12): pick a level you
 * administer, see who holds a role on it (and what they inherit from the
 * levels above), grant Admin, Editor or Read-only up to your own role, and
 * revoke. Grants inherit downward and only add access; a revoke applies on
 * that person's next request. Root never appears here. A
 * deactivated person keeps their roles, marked; they get no new ones.
 */
export function MembersScreen({ orgId }: { orgId?: string }) {
  const heading = useRef<HTMLHeadingElement>(null)
  useHeadingFocus(heading)
  const root = !!useSession().data?.user?.root
  const org = useOrg(orgId ?? '')
  const missing = !!orgId && isNotFound(org.error)
  useScreenTitle(missing ? undefined : 'Members')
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

  const levels = (() => {
    const role = (scope: Parameters<typeof roleFor>[1]): Role => (root ? 'admin' : roleFor(access.data, scope))
    const out: Level[] = []
    if (!org.data) return out
    out.push({ kind: 'org', id: org.data.id, label: org.data.name, role: role({}) })
    workspaces.forEach((w, i) => {
      out.push({ kind: 'workspace', id: w.id, label: `${w.name} (workspace)`, role: role({ workspaceId: w.id }) })
      if (w.kbEnabled) out.push({ kind: 'kb', id: w.kbId, label: `${w.name} › Knowledge`, role: role({ workspaceId: w.id, kbId: w.kbId }) })
      for (const p of projectLists[i]?.data?.projects ?? []) {
        out.push({ kind: 'project', id: p.id, label: `${w.name} › ${p.name} (${p.keyPrefix})`, role: role({ workspaceId: w.id, projectId: p.id }) })
      }
    })
    return out.filter((l) => atLeast(l.role, 'admin'))
  })()

  const [chosen, setChosen] = useState<string>('')
  const level = levels.find((l) => `${l.kind}:${l.id}` === chosen) ?? levels[0]
  const selectId = useId()

  if (missing) return <NotFound />

  let body
  if (!orgId) body = <p className={hint.quietNote}>Open Members from an organization.</p>
  else if (org.isPending || (!root && access.isPending)) body = <p className={hint.quietNote}>Loading…</p>
  else if (!org.data) body = <NotLoaded what="Members" onRetry={() => void org.refetch()} />
  else if (!level) body = <p className={hint.quietNote}>You don’t administer anything in this organization.</p>
  else
    body = (
      <>
        <label className={field.fieldLabel} htmlFor={selectId}>
          Level
        </label>
        <Select id={selectId} value={`${level.kind}:${level.id}`} onChange={setChosen} options={levels.map((l) => ({ value: `${l.kind}:${l.id}`, label: l.label }))} data-testid="member-level" />
        <MemberList key={`${level.kind}:${level.id}`} orgId={orgId} level={level} levels={levels} />
      </>
    )

  return (
    <section className={settingsScreen.settingsScreen} aria-labelledby="members-title" data-testid="members-screen">
      <h1 className={settingsScreen.screenTitle} id="members-title" ref={heading} tabIndex={-1}>
        Members
      </h1>
      <p className={settingsScreen.screenLead}>A role on a level covers everything inside it. Changes apply on each person’s next request.</p>
      {body}
    </section>
  )
}

function MemberList({ orgId, level, levels }: { orgId: string; level: Level; levels: Level[] }) {
  const qc = useQueryClient()
  const members = useMembers(orgId, level.kind, level.id)
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState<string | null>(null)
  const inFlight = useRef(false)
  const where = (m: MemberJSON) => levels.find((l) => l.kind === m.resourceKind && l.id === m.resourceId)?.label ?? 'a level above'

  const revoke = async (m: MemberJSON) => {
    // One change at a time: a second press while one is in flight does nothing.
    if (inFlight.current) return
    inFlight.current = true
    setBusy(m.userId)
    setError(null)
    try {
      await revokeRole(qc, orgId, m.userId, level.kind, level.id)
      announce(`Removed ${m.username}’s role`)
    } catch (err) {
      setError(accountErrorCopy(err))
      announce(accountErrorCopy(err), 'assertive')
    } finally {
      inFlight.current = false
      setBusy(null)
    }
  }

  return (
    <div className={settingsScreen.settingsSection}>
      <h2 className={settingsScreen.sectionTitle}>Who has access</h2>
      {members.isPending ? (
        <p className={hint.quietNote}>Loading…</p>
      ) : members.isError ? (
        <p className={hint.quietNote}>{accountErrorCopy(members.error)}</p>
      ) : members.data.length === 0 ? (
        <p className={hint.quietNote} data-testid="no-members">
          No one has a role here yet.
        </p>
      ) : (
        <ul className={accountList.accountList} data-testid="member-list">
          {members.data.map((m) => (
            <li key={`${m.userId}:${m.resourceKind}:${m.resourceId}`} className={accountList.accountRow} data-testid="member-row" data-inherited={m.inherited || undefined} data-deactivated={m.deactivated || undefined}>
              <div className={accountList.accountText}>
                <p className={accountList.accountHead}>
                  <span className={accountList.accountName}>{m.username}</span>
                  <span className={hint.metaHint}>{roleName[m.role]}</span>
                </p>
                {(m.inherited || m.deactivated) && (
                  <p className={accountList.accountMeta}>
                    {m.inherited && <span>From {where(m)}</span>}
                    {m.deactivated && <span>Deactivated</span>}
                  </p>
                )}
              </div>
              {!m.inherited && atLeast(level.role, m.role) && (
                <Button kind="delete" size="small" busy={busy === m.userId} busyLabel="Revoking…" aria-disabled={busy !== null || undefined} onClick={() => void revoke(m)} aria-label={`Revoke ${m.username}’s role`} data-testid="revoke-member">
                  Revoke
                </Button>
              )}
            </li>
          ))}
        </ul>
      )}
      {error && <p className={field.fieldError}>{error}</p>}
      <GrantForm orgId={orgId} level={level} />
    </div>
  )
}

function GrantForm({ orgId, level }: { orgId: string; level: Level }) {
  const qc = useQueryClient()
  const users = useUsers()
  const root = !!useSession().data?.user?.root
  const id = useId()
  const [userId, setUserId] = useState('')
  const [role, setRole] = useState<Role>('read_only')
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  // FR-12: root is never offered; nor are deactivated accounts.
  const people = (users.data ?? []).filter((u) => !u.root && !u.deactivated)
  const roles = grantable.filter((r) => atLeast(level.role, r))

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    if (busy) return
    if (!userId) {
      announce('Choose a person.', 'assertive')
      return setError('Choose a person.')
    }
    setBusy(true)
    setError(null)
    // Named before the lists refresh; a person no longer listed is still named.
    const name = people.find((u) => u.id === userId)?.username ?? 'That person'
    try {
      await grantRole(qc, orgId, userId, level.kind, level.id, role)
      announce(`${name} is now ${roleName[role]} on ${level.label}`)
      setUserId('')
    } catch (err) {
      setError(accountErrorCopy(err))
      announce(accountErrorCopy(err), 'assertive')
    } finally {
      setBusy(false)
    }
  }

  return (
    <form className={styles.grantForm} onSubmit={(e) => void submit(e)} noValidate data-testid="grant-form">
      <h2 className={settingsScreen.sectionTitle}>Give a role</h2>
      <div className={styles.grantRow}>
        <label className={srOnly.srOnly} htmlFor={`${id}-user`}>
          Person
        </label>
        <Select
          id={`${id}-user`}
          className={styles.grantSelect}
          placeholder="Choose a person…"
          options={people.map((u) => ({ value: u.id, label: u.username }))}
          value={userId}
          onChange={(next) => {
            setUserId(next)
            setError(null)
          }}
          busy={busy}
          invalid={!!error}
          aria-describedby={error ? `${id}-error` : undefined}
          data-testid="grant-user"
        />
        <label className={srOnly.srOnly} htmlFor={`${id}-role`}>
          Role
        </label>
        <Select id={`${id}-role`} className={styles.grantSelect} options={roles.map((r) => ({ value: r, label: roleName[r] }))} value={role} onChange={setRole} busy={busy} data-testid="grant-role" />
        <Button type="submit" kind="main" busy={busy} busyLabel="Saving…" data-testid="grant">
          Give role
        </Button>
      </div>
      {!root && (
        <p className={hint.quietNote} data-testid="grant-scope-note">
          Lists the people with a role in what you administer, and the people you added.
        </p>
      )}
      {error && <p className={field.fieldError} id={`${id}-error`}>{error}</p>}
    </form>
  )
}
