import { useQueryClient } from '@tanstack/react-query'
import { useParams } from '@tanstack/react-router'
import { useRef, useState } from 'react'
import { ApiError } from '../../data/client'
import { relativeTime } from '../../data/history'
import { changeTrashedItem, useWorkspaceTrash, type TrashedItem } from '../../data/trash'
import { useHeadingFocus } from '../../ui/focus'
import { FolderIcon, IssueIcon, PageIcon } from '../../ui/icons'
import { useKbContext } from '../kb/context'
import { Confirm } from '../settings/TrashSettings'
import '../activity/activity.css'
import '../settings/settings.css'

const icons = { folder: FolderIcon, issue: IssueIcon, page: PageIcon }
const losses = {
  folder: 'This deletes the folder and all contents trashed with it, including page versions and links.',
  page: 'This deletes the page, its versions and links.',
  issue: 'This deletes the issue, its comments, versions and links, and any sub-issues trashed with it.',
}

function errorMessage(error: unknown) {
  if (error instanceof ApiError) {
    if (error.details?.reason === 'name_taken') return 'That name is already in use. Rename the other item, then try again.'
    if (error.details?.reason === 'parent_trashed') return 'Restore the parent first, then try again.'
    if (error.code === 'forbidden') return 'You no longer have permission to do that.'
    if (error.code === 'not_found') return 'The item is no longer in Trash or you no longer have access.'
  }
  return 'Couldn’t complete the request. Try again.'
}

export function WorkspaceTrashScreen() {
  const { orgId, ws } = useKbContext()
  const { wsId } = useParams({ strict: false })
  const heading = useRef<HTMLHeadingElement>(null)
  useHeadingFocus(heading)
  if (wsId !== ws.id) return <div className="kb-state" role="alert">Not found or no access.</div>
  return (
    <section className="activity-screen" aria-labelledby="workspace-trash-title" data-testid="workspace-trash">
      <header className="activity-screen-head">
        <h1 className="activity-title" id="workspace-trash-title" ref={heading} tabIndex={-1}>Trash</h1>
        <p className="activity-sub">Deleted pages, folders and issues in {ws.name} stay here until restored or permanently deleted.</p>
      </header>
      <TrashItems key={ws.id} orgId={orgId} workspaceId={ws.id} />
    </section>
  )
}

function TrashItems({ orgId, workspaceId }: { orgId: string; workspaceId: string }) {
  const qc = useQueryClient()
  const trash = useWorkspaceTrash(orgId, workspaceId)
  const [purging, setPurging] = useState<TrashedItem | null>(null)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')
  const run = async (item: TrashedItem, action: 'restore' | 'purge') => {
    if (busy) return
    setPurging(null)
    setBusy(true)
    setNotice('')
    setError('')
    try {
      const location = await changeTrashedItem(qc, orgId, workspaceId, item, action)
      setNotice(action === 'restore' ? `Restored ${item.name} to ${location}.` : `Deleted ${item.name} permanently.`)
    } catch (err) {
      setError(errorMessage(err))
      void trash.refetch()
    } finally {
      setBusy(false)
    }
  }
  if (trash.isPending) return <p role="status">Loading Trash…</p>
  if (trash.isError) {
    return (
      <div role="alert">
        {trash.error instanceof ApiError && [403, 404].includes(trash.error.status)
          ? 'Workspace not found or no access.'
          : 'Couldn’t load Trash.'}
        <button type="button" className="btn-ghost btn-small" onClick={() => void trash.refetch()}>Retry</button>
      </div>
    )
  }
  return (
    <>
      <div role="status" className="token-note">{notice}</div>
      {error && <p className="field-error" role="alert">{error}</p>}
      {trash.data.length === 0 && <p className="token-note" role="status" data-testid="trash-empty">No deleted items to show.</p>}
      <ul className="template-list">
        {trash.data.map((item) => {
          const Icon = icons[item.itemKind]
          return (
            <li key={item.trashUnitId} className="template-row trash-row" data-testid="trash-row">
              <span className="trash-text">
                <span className="trash-name"><Icon size={16} /> {item.name}</span>
                <span className="token-hint">
                  {item.itemKind} · {item.location} · deleted by {item.actorLabel}{' '}
                  <time dateTime={item.trashedAt} title={new Date(item.trashedAt).toLocaleString()}>{relativeTime(item.trashedAt)}</time>
                </span>
                {item.parentTrashed && <span className="token-hint">Restore the parent first.</span>}
              </span>
              <span className="template-row-actions">
                <button type="button" className="btn-ghost btn-small" data-testid="trash-restore"
                  disabled={busy || item.parentTrashed} aria-label={`Restore ${item.name}`}
                  onClick={() => void run(item, 'restore')}>Restore</button>
                {item.canPurge && (
                  <button type="button" className="btn-danger" data-testid="trash-purge"
                    disabled={busy} aria-label={`Delete ${item.name} permanently`}
                    onClick={() => setPurging(item)}>Delete permanently…</button>
                )}
              </span>
            </li>
          )
        })}
      </ul>
      {purging && (
        <Confirm title={`Delete ${purging.name} permanently?`} testId="purge-dialog" action="Delete permanently"
          typeToConfirm={purging.name} onCancel={() => setPurging(null)} onConfirm={() => void run(purging, 'purge')}>
          {losses[purging.itemKind]} This can’t be undone.
        </Confirm>
      )}
    </>
  )
}
