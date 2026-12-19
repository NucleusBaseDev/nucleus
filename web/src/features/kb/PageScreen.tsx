import { useQuery } from '@tanstack/react-query'
import { useCallback, useEffect, useRef, useState } from 'react'
import { createPortal } from 'react-dom'
import { ApiError } from '../../data/client'
import { docText } from '../../data/kb'
import { useCanDecided } from '../../data/access'
import { useKb, useKbTree, useKbVersion, usePageMeta } from '../../data/kbHooks'
import { markdownToDoc } from '../../data/paste'
import { NucleusEditor } from '../../editor/Editor'
import type { Doc } from '../../editor/schema/model'
import { announce } from '../../ui/announce'
import { useCommands } from '../../ui/commands/registry'
import { BrandedLoader } from '../../ui/BrandedLoader'
import { SparkIcon } from '../../ui/icons'
import { PanelToggle } from '../../ui/PanelToggle'
import { useTopBar } from '../../ui/topBar'
import { usePanelShown } from '../../ui/usePanelShown'
import { useSaveOnLeave } from '../../ui/useSaveOnLeave'
import { EditButton } from '../edit/EditButton'
import { ItemTitle } from '../edit/ItemTitle'
import { useEditMode } from '../edit/useEditMode'
import { HistoryPanel, VersionControls } from '../history/HistoryPanel'
import { inSidePanel, useOpenVersion, useVersioning, type Versioning } from '../history/useVersioning'
import { VersionPreview } from '../history/VersionPreview'
import { useSafeReload } from '../history/useSafeReload'
import { BacklinksPanel } from '../links/BacklinksPanel'
import { useEditorFilesFor } from '../files/editorFiles'
import { useEditorLinksFor } from '../links/editorLinks'
import { ItemMeta } from '../meta/ItemMeta'
import { useKbContext } from './context'
import { peekTitleFocus, takeTitleFocus } from './treeUi'

/** Autosave runs this long after the last edit (and at once on pagehide). */
export const AUTOSAVE_MS = 600

/**
 * A KB page (DESIGN Editor & KB): the location path, the page name as the
 * display title, the meta line, the story 4 editor with live link chips and
 * the page and issue pickers, the Save status, and the Backlinks panel
 * beside it (below it when narrow), or the History panel when open. It opens
 * read-only (a page just created opens in edit mode); in edit mode the title
 * renames the page. Edits, ticked check boxes included, autosave through the
 * command queue; ⌘S saves a version. A stale save pauses autosave, keeps the
 * edits as a version and shows a notice offering Reload or Copy my text. An
 * AI-tagged page says so in a banner. `heading` (a section link's target) is
 * scrolled into view once the editor starts.
 */
export function PageScreen({ pageId, heading, version }: { pageId: string; heading?: string; version?: string }) {
  const { orgId, ws } = useKbContext()
  const kb = useKb()
  const links = useEditorLinksFor(orgId)
  const files = useEditorFilesFor(orgId, { kind: 'page', id: pageId })
  useKbVersion()
  const meta = usePageMeta(orgId, pageId)
  // Reopened from cache: the held tree shows at once, and the server is asked again.
  const content = useQuery({ ...kb.pageQuery(orgId, pageId), refetchOnMount: 'always' })
  const { model } = useKbTree(orgId, ws.id)
  // Read-only: no Edit, rename, ticking, Save version or Restore (FR-10).
  // Undecided while the role loads: controls wait, and so does a fresh
  // page's choice to open in edit mode.
  const canEditDecided = useCanDecided(orgId, { workspaceId: ws.id, kbId: ws.kbId })
  const canEdit = canEditDecided ?? false
  const topBar = useTopBar()
  const [sideVisible, setSideVisible] = usePanelShown('side')
  const toggleSide = () => {
    if (sideVisible && document.activeElement?.closest('.page-side-wrap')) {
      document.querySelector<HTMLButtonElement>('.panel-toggle[aria-keyshortcuts="]"]')?.focus()
    }
    setSideVisible(!sideVisible)
  }
  useCommands({ 'side.toggle': toggleSide })
  const [editorKey, setEditorKey] = useState(0)
  const [dirty, setDirty] = useState(false)
  const pending = useRef<(() => Doc) | null>(null)
  const latest = useRef<(() => Doc) | null>(null)
  const timer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined)
  const stale = kb.staleOf(pageId)
  useEffect(() => kb.registerEditorSnapshot(pageId, () => pending.current?.()), [kb, pageId])

  // Autosave: a pause in typing, leaving the page, hiding or closing the tab.
  const flush = useCallback(
    (keepalive = false) => {
      clearTimeout(timer.current)
      const read = pending.current
      pending.current = null
      setDirty(false)
      if (read) {
        if (kb.staleOf(pageId)) kb.updateStaleContent(orgId, pageId, read())
        else kb.updateContent(orgId, pageId, read(), { keepalive })
      }
      if (keepalive) return kb.queue.protectTarget(pageId)
      return true
    },
    [kb, orgId, pageId],
  )
  useSaveOnLeave(flush)

  const titleCommit = useRef<() => void>(() => {})
  const v = useVersioning({
    orgId,
    kind: 'page',
    itemId: pageId,
    flush: () => {
      titleCommit.current()
      flush()
    },
    revision: () => kb.pageMeta(orgId, pageId)?.revision,
    isPaused: () => !!kb.staleOf(pageId),
    readOnly: !canEdit,
    onRestored: () => {
      pending.current = null
      latest.current = null
      setEditorKey((k) => k + 1)
    },
  })
  useOpenVersion(v, version, !!content.data, useCallback(() => setSideVisible(true), [setSideVisible]))
  const [fresh] = useState(() => peekTitleFocus(pageId))
  const edit = useEditMode({
    initial: fresh ? canEditDecided : false,
    allowed: canEditDecided !== false,
    canEnter: () => canEdit && !!content.data,
    onEnter: () => v.preview(null),
    onLeave: () => flush(),
  })
  // A refused rename shows under the title; the name has already reverted.
  const onRefused = useCallback(
    (show: (message: string) => void) =>
      kb.onEvent((e) => {
        if (e.kind === 'rejected' && e.id === pageId && !e.create) show(e.message)
      }),
    [kb, pageId],
  )
  // Changed elsewhere since the held copy: shown at once in read mode (edit mode
  // waits, as a rebuild would drop the caret). Edits of this tab's own meet the
  // changed-page notice when they save.
  const incoming = kb.incomingOf(pageId)
  useEffect(() => {
    if (incoming && !edit.editing && !pending.current && kb.adoptIncoming(orgId, pageId)) {
      latest.current = null
      setEditorKey((k) => k + 1)
    }
  }, [incoming, edit.editing, kb, orgId, pageId])
  const kept = kb.keptNoticeOf(pageId)
  useEffect(() => {
    if (kept) announce(`Your edits were kept as version ${kept}.`)
  }, [kept])

  const onChange = (read: () => Doc) => {
    latest.current = read
    if (kb.staleOf(pageId)) {
      pending.current = null
      clearTimeout(timer.current)
      kb.updateStaleContent(orgId, pageId, read())
      return
    }
    pending.current = read
    setDirty(true)
    clearTimeout(timer.current)
    timer.current = setTimeout(() => flush(), AUTOSAVE_MS)
  }

  const reload = useSafeReload(stale, kb.queue.storageFailed, () => kb.keepStale(orgId, pageId), () => {
    clearTimeout(timer.current)
    pending.current = null
    latest.current = null
    setDirty(false)
    kb.reloadStale(orgId, pageId)
    setEditorKey((k) => k + 1)
  })

  if (content.isPending) return <BrandedLoader />
  // A failed refetch keeps the cached page (offline); a refusal does not.
  const refused = content.error instanceof ApiError && content.error.status >= 400 && content.error.status < 500
  if (content.isError && (!content.data || refused)) {
    const gone = content.error instanceof ApiError && content.error.code === 'not_found'
    return (
      <div className="kb-state" data-testid="route">
        {gone ? 'Not found or no access.' : 'This page could not be loaded.'}
      </div>
    )
  }

  const folderPath = meta && model ? (meta.folderId === model.homeId ? ['Home'] : model.path(meta.folderId)) : []
  const aiOnly = !!meta && (meta.tag || model?.tagOf(meta.folderId)) === 'ai'
  // By path, so folders of the same name read apart; undefined for one that is gone.
  const folderName = (id: string) => (!model ? '…' : id === model.homeId ? 'Home' : model.folders.has(id) ? model.path(id).join(' / ') : undefined)


  const copyText = async () => {
    const doc = latest.current?.() ?? stale?.local ?? content.data.content
    try {
      await navigator.clipboard.writeText(docText(doc))
      announce('Copied your text')
    } catch {
      announce('Couldn’t copy. Select the text and copy it instead.', 'assertive')
    }
  }

  const controls = inSidePanel(v, sideVisible, () => setSideVisible(true))
  const sideToggle = <PanelToggle side="right" shown={sideVisible} onToggle={toggleSide} />
  const location = (
    <p className="kb-path" data-testid="kb-path">
      <span>{ws.name}</span>
      {folderPath.map((n, i) => (
        <span key={i}>
          <span aria-hidden="true"> / </span>
          {n}
        </span>
      ))}
    </p>
  )
  const actions = (
    <div className="item-actions">
      <SaveStatus pageId={pageId} dirty={dirty} stale={!!stale && !stale.clean} updatedAt={meta?.updatedAt} v={v} />
      {canEdit && <EditButton edit={edit} />}
      <VersionControls v={controls} disabled={!!stale} />
    </div>
  )

  // Across the top of the box, above the top row (DESIGN components.ai-banner).
  const banner = aiOnly && (
    <p className="ai-banner" role="note" data-testid="ai-banner">
      <SparkIcon size={14} />
      Only AI is expected to change this page.
    </p>
  )

  return (
    <article className="page" data-testid="page" aria-labelledby="page-title-label">
      {topBar?.banner && banner && createPortal(banner, topBar.banner)}
      {!topBar && banner}
      {topBar?.start && createPortal(location, topBar.start)}
      {topBar?.end && createPortal(actions, topBar.end)}
      {topBar?.side && createPortal(sideToggle, topBar.side)}
      <div className="page-grid" data-side-hidden={!sideVisible || undefined}>
        <div className="page-main">
          {!topBar && (
            <div className="item-bar">
              {/* The location; the panel toggle ends its line, as it ends the issue's top bar. */}
              <div className="item-where">
                {location}
                {sideToggle}
              </div>
              {actions}
            </div>
          )}
          {stale && (
            <div className="notice" role="status" data-testid="stale-notice">
              <span>
                This page changed. {stale.latestBy ?? 'Someone'} saved a newer version.
                {stale.persisting && ' Your edits are waiting for browser storage; try again above before reloading.'}
                {stale.keepFailed && ' Your edits could not be kept as a version. Your draft is still here.'}
              </span>
              <span className="notice-actions">
                <button type="button" className="btn-small-primary" onClick={reload.request} disabled={reload.waiting || stale.persisting || kb.queue.storageFailed}>
                  {reload.waiting ? 'Saving…' : stale.keepFailed ? 'Retry' : 'Reload'}
                </button>
                <button type="button" className="btn-ghost btn-small" onClick={() => void copyText()}>
                  Copy my text
                </button>
                <button type="button" className="btn-ghost btn-small" disabled={stale.clean || reload.waiting || stale.persisting || kb.queue.storageFailed} onClick={() => {
                  flush()
                  if (!kb.keepStale(orgId, pageId)) announce('The original revision is unavailable. Copy your text to preserve it.', 'assertive')
                }}>Keep latest edits as a version</button>
              </span>
            </div>
          )}
          {!stale && kept && (
            <div className="notice" role="status" data-testid="kept-notice">
              <span>Your edits were kept as version {kept}.</span>
              <span className="notice-actions">
                <button type="button" className="btn-ghost btn-small" onClick={() => controls.setOpen(true)}>
                  Open history
                </button>
                <button type="button" className="btn-ghost btn-small" onClick={() => kb.dismissKept(pageId)}>
                  Dismiss
                </button>
              </span>
            </div>
          )}
          {v.note && <RestoreNote v={v} />}
          {v.previewId && (
            <div className="page-col">
              <VersionPreview
                orgId={orgId}
                kind="page"
                itemId={pageId}
                v={v}
                current={{ name: meta?.name ?? '', tree: content.data.content, attributes: { name: meta?.name ?? '', folderId: meta?.folderId } }}
                names={{ folder: folderName }}
              />
            </div>
          )}
          <div className="page-col" hidden={!!v.previewId}>
            <ItemTitle
              kind="page"
              value={meta?.name ?? ''}
              editing={edit.editing}
              onSave={(name, opts) => kb.renamePage(orgId, pageId, name, opts)}
              onRefused={onRefused}
              commitRef={titleCommit}
              takeSelect={() => takeTitleFocus(pageId)}
              onEnter={() => document.querySelector<HTMLElement>('[data-testid="editor"]')?.focus()}
            />
            <ItemMeta row={meta} testId="page-meta" />
            <NucleusEditor
              key={`${pageId}:${editorKey}`}
              initial={content.data.content}
              onChange={onChange}
              label="Page content"
              links={links}
              files={files}
              pasteMarkdown={markdownToDoc}
              scrollToBlock={heading}
              live
              allowHTMLPreview={!v.previewId}
              readOnly={!edit.editing || v.restoring}
              tickable={canEdit && !stale && !v.restoring}
              focusRequest={edit.focusRequest}
              onExit={edit.leave}
            />
          </div>
        </div>
        <div className="page-side-wrap" inert={!sideVisible}>
          {!meta?.pending && !meta?.failed &&
            (v.open ? <HistoryPanel orgId={orgId} kind="page" itemId={pageId} v={v} /> : <BacklinksPanel orgId={orgId} pageId={pageId} enabled={sideVisible} />)}
        </div>
      </div>
    </article>
  )
}

/** The outcome of a restore: what was restored and any field kept as it was. */
export function RestoreNote({ v }: { v: Versioning }) {
  return (
    <p className="restore-note" data-testid="restore-note">
      {v.note?.text}{' '}
      {v.note?.retry && (
        <button type="button" className="tree-note-btn" onClick={v.note.retry}>
          Try again
        </button>
      )}
      <button type="button" className="tree-note-btn" onClick={v.dismissNote}>
        Dismiss
      </button>
    </p>
  )
}

function relative(ms: number, now: number) {
  const s = Math.max(0, Math.round((now - ms) / 1000))
  if (s < 60) return 'now'
  const m = Math.round(s / 60)
  if (m < 60) return `${m} min ago`
  return new Date(ms).toLocaleTimeString(undefined, { hour: 'numeric', minute: '2-digit' })
}

/** Quiet top-right status (EXPERIENCE Save status); routine saves are not announced, a saved version is. */
function SaveStatus({ pageId, dirty, stale, updatedAt, v }: { pageId: string; dirty: boolean; stale: boolean; updatedAt?: string; v: Versioning }) {
  const kb = useKb()
  useKbVersion()
  const [now, setNow] = useState(() => Date.now())
  useEffect(() => {
    const t = setInterval(() => setNow(Date.now()), 20_000)
    return () => clearInterval(t)
  }, [])
  const failed = kb.failedFor(pageId)
  const saving = dirty || (kb.savingOf(pageId) && !failed)
  const error = kb.saveErrorOf(pageId) ?? (failed ? 'Couldn’t save' : undefined)
  const at = kb.savedAtOf(pageId) ?? (updatedAt ? Date.parse(updatedAt) : undefined)
  let state: string
  let text: string
  if (stale) {
    state = 'paused'
    text = 'Not saved'
  } else if (saving && kb.queue.storageFailed) {
    state = 'error'
    text = 'Couldn’t save offline copy'
  } else if (saving && kb.queue.offline) {
    state = 'offline'
    text = 'Offline — will retry'
  } else if (saving) {
    state = 'saving'
    text = 'Saving…'
  } else if (error) {
    state = 'error'
    text = error
  } else if (v.saved) {
    state = 'saved'
    text = v.saved
  } else {
    state = 'saved'
    text = `Saved · ${at ? relative(at, Math.max(now, at)) : 'now'}`
  }
  return (
    <p className="save-status" data-state={state} data-testid="save-status">
      <i aria-hidden="true" />
      {state === 'saved' && at && !v.saved ? <time dateTime={new Date(at).toISOString()}>{text}</time> : text}
      {failed && !saving && (
        <>
          <button type="button" className="tree-note-btn" onClick={() => kb.retry(failed.commandId)}>
            Retry
          </button>
          <button type="button" className="tree-note-btn" onClick={() => kb.discard(failed.commandId)}>
            Discard
          </button>
        </>
      )}
    </p>
  )
}
