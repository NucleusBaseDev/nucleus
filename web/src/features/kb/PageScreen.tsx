import { useQuery } from '@tanstack/react-query'
import { useCallback, useEffect, useRef, useState } from 'react'
import { ApiError } from '../../data/client'
import { docText, nameProblem } from '../../data/kb'
import { useKb, useKbTree, useKbVersion, usePageMeta } from '../../data/kbHooks'
import { NucleusEditor } from '../../editor/Editor'
import type { Doc } from '../../editor/schema/model'
import { announce } from '../../ui/announce'
import { usePanelShortcut } from '../../ui/shortcuts'
import { BrandedLoader } from '../../ui/BrandedLoader'
import { HistoryPanel, VersionControls } from '../history/HistoryPanel'
import { useVersioning, type Versioning } from '../history/useVersioning'
import { VersionPreview } from '../history/VersionPreview'
import { BacklinksPanel } from '../links/BacklinksPanel'
import { useEditorLinksFor } from '../links/editorLinks'
import { useKbContext } from './context'
import { takeTitleFocus } from './treeUi'

/** Autosave runs this long after the last edit (and at once on pagehide). */
export const AUTOSAVE_MS = 600

/**
 * A KB page (DESIGN Editor & KB): the location path, the page name as the
 * display title (editing it renames the page), the story 4 editor with live
 * link chips and the page and issue pickers, the Save status, and the
 * Backlinks panel beside it (below it when narrow), or the History panel
 * when open. Edits autosave through the command queue; ⌘S saves a version.
 * A stale save pauses autosave, keeps the edits as a version and shows a
 * notice offering Reload or Copy my text. `heading` (a section link's
 * target) is scrolled into view once the editor starts.
 */
export function PageScreen({ pageId, heading }: { pageId: string; heading?: string }) {
  const { orgId, ws } = useKbContext()
  const kb = useKb()
  const links = useEditorLinksFor(orgId)
  useKbVersion()
  const meta = usePageMeta(orgId, pageId)
  const content = useQuery(kb.pageQuery(orgId, pageId))
  const { model } = useKbTree(orgId, ws.id)
  const [sideVisible, setSideVisible] = useState(true)
  usePanelShortcut('r', () => setSideVisible((v) => !v))
  const [editorKey, setEditorKey] = useState(0)
  const [dirty, setDirty] = useState(false)
  const pending = useRef<(() => Doc) | null>(null)
  const latest = useRef<(() => Doc) | null>(null)
  const timer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined)
  const stale = kb.staleOf(pageId)

  // Autosave: a pause in typing, leaving the page, hiding or closing the tab.
  const flush = useCallback(
    (keepalive = false) => {
      clearTimeout(timer.current)
      const read = pending.current
      pending.current = null
      setDirty(false)
      if (read && !kb.staleOf(pageId)) kb.updateContent(orgId, pageId, read(), { keepalive })
    },
    [kb, orgId, pageId],
  )
  useEffect(() => {
    const onHide = () => flush(true)
    const onVisibility = () => document.visibilityState === 'hidden' && flush(true)
    window.addEventListener('pagehide', onHide)
    document.addEventListener('visibilitychange', onVisibility)
    return () => {
      window.removeEventListener('pagehide', onHide)
      document.removeEventListener('visibilitychange', onVisibility)
      flush()
    }
  }, [flush])

  const v = useVersioning({
    orgId,
    kind: 'page',
    itemId: pageId,
    flush,
    revision: () => kb.pageMeta(orgId, pageId)?.revision,
    isPaused: () => !!kb.staleOf(pageId),
    onRestored: () => {
      pending.current = null
      latest.current = null
      setEditorKey((k) => k + 1)
    },
  })
  const kept = kb.keptNoticeOf(pageId)
  useEffect(() => {
    if (kept) announce(`Your edits were kept as version ${kept}.`)
  }, [kept])

  const onChange = (read: () => Doc) => {
    latest.current = read
    if (kb.staleOf(pageId)) return
    pending.current = read
    setDirty(true)
    clearTimeout(timer.current)
    timer.current = setTimeout(() => flush(), AUTOSAVE_MS)
  }

  if (content.isPending) return <BrandedLoader />
  if (content.isError) {
    const gone = content.error instanceof ApiError && content.error.code === 'not_found'
    return (
      <div className="kb-state" data-testid="route">
        {gone ? 'Not found or no access.' : 'This page could not be loaded.'}
      </div>
    )
  }

  const folderPath = meta && model ? (meta.folderId === model.homeId ? ['Home'] : model.path(meta.folderId)) : []

  const reload = () => {
    clearTimeout(timer.current)
    pending.current = null
    latest.current = null
    setDirty(false)
    kb.reloadStale(orgId, pageId)
    setEditorKey((k) => k + 1)
  }
  const copyText = async () => {
    const doc = latest.current?.() ?? stale?.local ?? content.data.content
    try {
      await navigator.clipboard.writeText(docText(doc))
      kb.copiedStale(pageId)
      announce('Copied your text')
    } catch {
      announce('Couldn’t copy. Select the text and copy it instead.', 'assertive')
    }
  }

  return (
    <article className="page" data-testid="page" aria-labelledby="page-title-label">
      {stale && (
        <div className="notice" role="status" data-testid="stale-notice">
          <span>
            This page changed. {stale.latestBy ?? 'Someone'} saved a newer version.
            {stale.keepFailed && ' Your edits could not be kept as a version: copy them before you reload.'}
          </span>
          <span className="notice-actions">
            <button type="button" className="btn-small-primary" onClick={reload}>
              Reload
            </button>
            <button type="button" className="btn-ghost btn-small" onClick={() => void copyText()}>
              Copy my text
            </button>
          </span>
        </div>
      )}
      {!stale && kept && (
        <div className="notice" role="status" data-testid="kept-notice">
          <span>Your edits were kept as version {kept}.</span>
          <span className="notice-actions">
            <button type="button" className="btn-ghost btn-small" onClick={() => v.setOpen(true)}>
              Open history
            </button>
            <button type="button" className="btn-ghost btn-small" onClick={() => kb.dismissKept(pageId)}>
              Dismiss
            </button>
          </span>
        </div>
      )}
      <div className="page-grid" data-side-hidden={!sideVisible || undefined}>
        <div className="page-main">
          <div className="page-top">
            <button type="button" className="version-btn" aria-expanded={sideVisible} aria-keyshortcuts="Meta+Alt+Shift+R Control+Alt+Shift+R" onClick={() => setSideVisible((x) => !x)}>{sideVisible ? "Hide side panel" : "Show side panel"}</button>
            <SaveStatus pageId={pageId} dirty={dirty} stale={!!stale} updatedAt={meta?.updatedAt} v={v} />
            <VersionControls v={v} disabled={!!stale} />
          </div>
          {v.note && <RestoreNote v={v} />}
          {v.previewId && (
            <div className="page-col">
              <VersionPreview orgId={orgId} kind="page" itemId={pageId} v={v} current={{ name: meta?.name ?? "", tree: content.data.content, attributes: { name: meta?.name ?? "", folderId: meta?.folderId } }} />
            </div>
          )}
            <div className="page-col" hidden={!!v.previewId}>
              <p className="kb-path" data-testid="kb-path">
                <span>{ws.name}</span>
                {folderPath.map((n, i) => (
                  <span key={i}>
                    <span aria-hidden="true"> / </span>
                    {n}
                  </span>
                ))}
              </p>
              <PageTitle pageId={pageId} name={meta?.name ?? ''} />
              <NucleusEditor
                key={`${pageId}:${editorKey}`}
                initial={content.data.content}
                onChange={onChange}
                label="Page content"
                links={links}
                scrollToBlock={heading}
                readOnly={v.restoring}
              />
            </div>
        </div>
        {sideVisible && !meta?.pending &&
          !meta?.failed &&
          (v.open ? <HistoryPanel orgId={orgId} kind="page" itemId={pageId} v={v} /> : <BacklinksPanel orgId={orgId} pageId={pageId} />)}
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

function PageTitle({ pageId, name }: { pageId: string; name: string }) {
  const { orgId } = useKbContext()
  const kb = useKb()
  const [draft, setDraft] = useState<string | null>(null)
  const [error, setError] = useState<string | null>(null)
  const ref = useRef<HTMLTextAreaElement>(null)
  const cancelled = useRef(false)

  useEffect(() => {
    if (takeTitleFocus(pageId)) {
      ref.current?.focus()
      ref.current?.select()
    }
  }, [pageId])

  // A refused rename shows here; the name has already reverted.
  useEffect(
    () =>
      kb.onEvent((e) => {
        if (e.kind === 'rejected' && e.id === pageId && !e.create) setError(e.message)
      }),
    [kb, pageId],
  )

  const commit = () => {
    const cancel = cancelled.current
    cancelled.current = false
    if (draft === null) return
    const next = draft.trim()
    setDraft(null)
    if (cancel) return
    if (next === name) return
    const problem = nameProblem(next)
    if (problem) {
      setError(problem)
      announce(problem, 'assertive')
      return
    }
    setError(null)
    kb.renamePage(orgId, pageId, next)
  }

  return (
    <>
      <h1 className="page-title" id="page-title-label">
        <textarea
          ref={ref}
          className="page-title-input"
          aria-label="Page name"
          value={draft ?? name}
          rows={1}
          aria-describedby={error ? 'page-title-error' : undefined}
          onFocus={() => setDraft(name)}
          onChange={(e) => setDraft(e.target.value)}
          onBlur={commit}
          onKeyDown={(e) => {
            // Both keys leave the field; its blur commits (once), unless Esc cancelled.
            if (e.key === 'Enter') {
              e.preventDefault()
              document.querySelector<HTMLElement>('[data-testid="editor"]')?.focus()
            } else if (e.key === 'Escape') {
              e.preventDefault()
              cancelled.current = true
              e.currentTarget.blur()
            }
          }}
        />
        <span className="page-title-sizer" aria-hidden="true">{(draft ?? name) || " "}</span>
      </h1>
      {error && (
        <p className="page-title-error" id="page-title-error" data-testid="title-error">
          {error}
        </p>
      )}
    </>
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
