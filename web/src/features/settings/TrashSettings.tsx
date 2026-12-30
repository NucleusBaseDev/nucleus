import { useQueryClient } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { useState } from 'react'
import { ApiError } from '../../data/client'
import { relativeTime } from '../../data/history'
import {
  purgeContainer,
  purgeOrg,
  restoreContainer,
  restoreOrg,
  trashContainer,
  trashOrg,
  useTrash,
  useTrashedOrgs,
} from '../../data/trash'
import { announce } from '../../ui/announce'
import { Confirm } from '../../ui/Confirm'
import settingsScreen from './settingsScreen.module.css'
import button from '../../ui/button.module.css'
import field from '../../ui/field.module.css'
import hint from '../../ui/hint.module.css'
import rowList from '../../ui/rowList.module.css'

// FEN-59 (FR-20, FR-21): delete a project, workspace or organization to the
// trash from its settings, and restore or permanently delete what is in the
// trash of the level above.

type Level = 'org' | 'workspace' | 'project'

const noun: Record<Level, string> = { org: 'organization', workspace: 'workspace', project: 'project' }

/** What moves with a container, in the words of the confirmation. */
const moves: Record<Level, string> = {
  project: 'its issues, statuses, issue types and labels go with it. Admins of the workspace can restore it from the workspace’s trash.',
  workspace: 'its knowledge base, pages and projects go with it. Admins of the organization can restore it from the organization’s trash.',
  org: 'its workspaces, pages, projects and issues go with it. Only the instance’s root user can restore it; until then nobody, you included, can open it.',
}

function errorCopy(err: unknown): string {
  if (!(err instanceof ApiError)) return 'Couldn’t do that. Try again.'
  switch (typeof err.details?.reason === 'string' ? err.details.reason : '') {
    case 'last':
      return 'An organization keeps at least one workspace. Create another before deleting this one.'
    case 'parent_trashed':
      return 'Its workspace is in the trash. Restore the workspace first; the project comes back with it.'
    case 'name_taken':
      return 'Another workspace has this name now. Rename that one first.'
    case 'not_trashed':
      return 'It isn’t in the trash any more.'
  }
  if (err.status === 0) return 'You’re offline. Try again when the connection is back.'
  if (err.code === 'forbidden' || err.code === 'not_found') return 'Only an admin can do that.'
  return 'Couldn’t do that. Try again.'
}

/**
 * Settings' Delete section for a container its admin is looking at: the
 * confirmation names what moves to the trash, and the app then leaves the
 * deleted container.
 */
export function DeleteContainer({ level, orgId, id, name, workspaceId }: { level: Level; orgId: string; id: string; name: string; workspaceId?: string }) {
  const qc = useQueryClient()
  const navigate = useNavigate()
  const [open, setOpen] = useState(false)
  const [error, setError] = useState('')
  const what = noun[level]
  const go = async () => {
    setOpen(false)
    setError('')
    try {
      if (level === 'org') await trashOrg(qc, orgId)
      else await trashContainer(qc, orgId, level, id)
      announce(`Moved ${name} to the trash`)
      if (level === 'project' && workspaceId) void navigate({ to: '/o/$orgId/w/$wsId', params: { orgId, wsId: workspaceId } })
      else if (level === 'workspace') void navigate({ to: '/o/$orgId', params: { orgId } })
      else void navigate({ to: '/' })
    } catch (err) {
      const text = errorCopy(err)
      setError(text)
      announce(text, 'assertive')
    }
  }
  return (
    <section className={settingsScreen.settingsSection} aria-labelledby={`delete-${level}`} data-testid="delete-container">
      <h2 className={settingsScreen.sectionTitle} id={`delete-${level}`}>
        Delete {what}
      </h2>
      <p className={settingsScreen.sectionHelp}>Moves {name} and everything in it to the trash.</p>
      <button type="button" className={button.dangerButton} onClick={() => setOpen(true)} data-testid={`delete-${level}`}>
        Delete {what}…
      </button>
      {error && (
        <p className={field.fieldError} role="alert" data-testid="delete-error">
          {error}
        </p>
      )}
      {open && (
        <Confirm title={`Move ${name} to the trash?`} testId="delete-dialog" action={`Delete ${what}`} onCancel={() => setOpen(false)} onConfirm={() => void go()}>
          {name} and everything in it move to the trash: {moves[level]}
        </Confirm>
      )}
    </section>
  )
}

type Row = { id: string; name: string; holds: string; lost: string; by: string; at: string }

/** "just now", "5 min ago", "on 11 Dec". */
function when(iso: string) {
  const t = relativeTime(iso)
  if (t === 'now') return 'just now'
  return t.endsWith(' ago') ? t : `on ${t}`
}

const plural = (n: number, one: string, many = `${one}s`) => `${n} ${n === 1 ? one : many}`

/** The list of a trash, with Restore and a permanent delete that names what is lost. */
function TrashList({ rows, emptyText, onRestore, onPurge }: {
  rows: Row[]
  emptyText: string
  onRestore: (r: Row) => Promise<void>
  onPurge: (r: Row) => Promise<void>
}) {
  const [purging, setPurging] = useState<Row | null>(null)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const run = async (fn: () => Promise<void>, done: string) => {
    if (busy) return
    setBusy(true)
    setError('')
    try {
      await fn()
      announce(done)
    } catch (err) {
      const text = errorCopy(err)
      setError(text)
      announce(text, 'assertive')
    } finally {
      setBusy(false)
    }
  }
  return (
    <section className={settingsScreen.settingsSection} aria-labelledby="trash-title" data-testid="trash">
      <h2 className={settingsScreen.sectionTitle} id="trash-title">
        Trash
      </h2>
      <p className={settingsScreen.sectionHelp}>Nothing here expires. Restore brings an item back as it was; Delete permanently can’t be undone.</p>
      {rows.length === 0 ? (
        <p className={hint.quietNote} data-testid="trash-empty">
          {emptyText}
        </p>
      ) : (
        <ul className={rowList.rowList}>
          {rows.map((r) => (
            <li key={r.id} className={`${rowList.listRow} ${rowList.trashRow}`} data-testid="trash-row">
              <span className={rowList.trashText}>
                <span className={rowList.trashName}>{r.name}</span>
                <span className={hint.monoHint}>
                  {r.holds} · deleted by {r.by} {when(r.at)}
                </span>
              </span>
              <span className={rowList.rowActions}>
                <button type="button" className={`${button.ghostButton} ${button.smallButton}`} aria-disabled={busy || undefined} data-testid="trash-restore"
                  onClick={() => void run(() => onRestore(r), `Restored ${r.name}`)}>
                  Restore
                </button>
                <button type="button" className={button.dangerButton} aria-disabled={busy || undefined} data-testid="trash-purge"
                  onClick={() => !busy && setPurging(r)}>
                  Delete permanently…
                </button>
              </span>
            </li>
          ))}
        </ul>
      )}
      {error && (
        <p className={field.fieldError} role="alert" data-testid="trash-error">
          {error}
        </p>
      )}
      {purging && (
        <Confirm title={`Delete ${purging.name} permanently?`} testId="purge-dialog" action="Delete permanently" typeToConfirm={purging.name}
          onCancel={() => setPurging(null)}
          onConfirm={() => {
            const r = purging
            setPurging(null)
            void run(() => onPurge(r), `Deleted ${r.name} permanently`)
          }}>
          {purging.name} and {purging.lost} are deleted for good. This can’t be undone.
        </Confirm>
      )}
    </section>
  )
}

/** The trash of an organization (its workspaces) or a workspace (its projects). */
export function ContainerTrash({ orgId, level, scopeId }: { orgId: string; level: 'org' | 'workspace'; scopeId: string }) {
  const qc = useQueryClient()
  const trash = useTrash(orgId)
  if (trash.isPending) return null
  if (trash.isError) return <p className={hint.quietNote}>The trash couldn’t be loaded.</p>
  const rows: Row[] = trash.data
    .filter((t) => (level === 'org' ? t.itemKind === 'workspace' : t.itemKind === 'project' && t.workspaceId === scopeId))
    .map((t) => ({
      id: t.itemId,
      name: t.keyPrefix ? `${t.name} (${t.keyPrefix})` : t.name,
      holds:
        t.itemKind === 'project'
          ? plural(t.issues, 'issue')
          : `${plural(t.projects, 'project')}, ${plural(t.issues, 'issue')}, ${plural(t.pages, 'page')}`,
      lost:
        t.itemKind === 'project'
          ? `its ${plural(t.issues, 'issue')}, statuses, issue types and labels`
          : `its knowledge base with ${plural(t.pages, 'page')}, and ${plural(t.projects, 'project')} with ${plural(t.issues, 'issue')}`,
      by: t.actorLabel,
      at: t.trashedAt,
    }))
  const kind = level === 'org' ? 'workspace' : 'project'
  return (
    <TrashList
      rows={rows}
      emptyText={`No deleted ${kind}s.`}
      onRestore={(r) => restoreContainer(qc, orgId, kind, r.id)}
      onPurge={(r) => purgeContainer(qc, orgId, kind, r.id)}
    />
  )
}

/** The instance trash: deleted organizations, root only. */
export function OrgTrash() {
  const qc = useQueryClient()
  const trash = useTrashedOrgs(true)
  if (trash.isPending) return null
  if (trash.isError) return <p className={hint.quietNote}>The trash couldn’t be loaded.</p>
  const rows: Row[] = trash.data.map((o) => ({
    id: o.orgId, name: o.name, holds: 'organization', lost: 'everything in it', by: o.trashedLabel, at: o.trashedAt,
  }))
  return (
    <TrashList rows={rows} emptyText="No deleted organizations." onRestore={(r) => restoreOrg(qc, r.id)} onPurge={(r) => purgeOrg(qc, r.id)} />
  )
}
