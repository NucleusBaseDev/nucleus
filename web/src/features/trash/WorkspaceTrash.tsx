import { useQueryClient } from '@tanstack/react-query'
import { useId, useState } from 'react'
import { ApiError } from '../../data/client'
import { changeTrashedItem, useWorkspaceTrash, type TrashedItem } from '../../data/trash'
import { Button } from '../../ui/Button'
import { DateText } from '../../ui/DateText'
import { FolderIcon, IssueIcon, PageIcon } from '../../ui/icons'
import { Confirm } from '../../ui/Confirm'
import field from '../../ui/field.module.css'
import hint from '../../ui/hint.module.css'
import rowList from '../../ui/rowList.module.css'
import styles from './WorkspaceTrash.module.css'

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

/** What was deleted in a workspace, with Restore, and a permanent delete for those who may. */
export function WorkspaceTrash({ orgId, workspace }: { orgId: string; workspace: { id: string; name: string } }) {
  const id = useId()
  return (
    <section aria-labelledby={id} data-testid="workspace-trash">
      <h2 className={styles.title} id={id}>Deleted pages, folders and issues in {workspace.name}</h2>
      <TrashItems orgId={orgId} workspaceId={workspace.id} />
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
        <Button size="small" onClick={() => void trash.refetch()}>Retry</Button>
      </div>
    )
  }
  return (
    <>
      <div role="status" className={hint.quietNote}>{notice}</div>
      {error && <p className={field.fieldError} role="alert">{error}</p>}
      {trash.data.length === 0 && <p className={hint.quietNote} role="status" data-testid="trash-empty">No deleted items to show.</p>}
      <ul className={rowList.rowList}>
        {trash.data.map((item) => {
          const Icon = icons[item.itemKind]
          return (
            <li key={item.trashUnitId} className={`${rowList.listRow} ${rowList.trashRow}`} data-testid="trash-row">
              <span className={rowList.trashText}>
                <span className={rowList.trashName}><Icon size={16} /> {item.name}</span>
                <span className={hint.metaHint}>
                  {item.itemKind} · {item.location} · deleted by {item.actorLabel} · <DateText at={item.trashedAt} />
                </span>
                {item.parentTrashed && <span className={hint.metaHint} id={`blocked-${item.trashUnitId}`}>Restore the parent first.</span>}
              </span>
              <span className={rowList.rowActions}>
                <Button size="small" data-date-of-row="" data-testid="trash-restore"
                  busy={busy} aria-disabled={item.parentTrashed || undefined} aria-describedby={item.parentTrashed ? `blocked-${item.trashUnitId}` : undefined}
                  aria-label={`Restore ${item.name}`} onClick={() => !item.parentTrashed && void run(item, 'restore')}>Restore</Button>
                {item.canPurge && (
                  <Button kind="delete" size="small" data-testid="trash-purge"
                    busy={busy} aria-label={`Delete ${item.name} permanently`}
                    onClick={() => setPurging(item)}>Delete permanently…</Button>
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
