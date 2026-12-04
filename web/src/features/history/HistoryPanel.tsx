import { useEffect, useState } from 'react'
import type { VersionItemKind } from '../../data/client'
import { relativeTime, versionKindLabel } from '../../data/history'
import { useVersions } from '../../data/historyHooks'
import type { Versioning } from './useVersioning'
import './history.css'

/**
 * The History panel (DESIGN History panel; EXPERIENCE History): the item's
 * retained versions, newest first, each with its mono version number,
 * author label and relative time. Selecting a row previews that version
 * read-only in the main column; Restore restores the selected one. Beside
 * the content on wide screens, below it when narrower.
 */
export function HistoryPanel({ orgId, kind, itemId, v }: { orgId: string; kind: VersionItemKind; itemId: string; v: Versioning }) {
  const q = useVersions(orgId, kind, itemId)
  const versions = q.data?.pages.flatMap((p) => p.versions) ?? []
  const selected = versions.find((x) => x.id === v.previewId)
  const [now, setNow] = useState(() => Date.now())
  useEffect(() => {
    const t = setInterval(() => setNow(Date.now()), 30_000)
    return () => clearInterval(t)
  }, [])

  return (
    <aside className="history" aria-labelledby="history-label" data-testid="history-panel">
      <div className="history-head">
        <h2 className="history-label" id="history-label">
          History
        </h2>
        <button type="button" className="tree-note-btn" onClick={v.toggle} data-testid="history-close">
          Close
        </button>
      </div>
      {q.isPending && <p className="history-note">Loading…</p>}
      {q.isError && <p className="history-note">History could not be loaded.</p>}
      {q.data && versions.length === 0 && (
        <p className="history-note" data-testid="history-empty">
          No saved versions yet. <kbd>⌘S</kbd> saves one.
        </p>
      )}
      {versions.length > 0 && (
        <ul className="history-list" aria-label="Versions">
          {versions.map((x) => (
            <li key={x.id}>
              <button
                type="button"
                className="history-row"
                aria-pressed={x.id === v.previewId}
                onClick={() => v.preview(x.id === v.previewId ? null : x.id)}
                data-testid="history-row"
                title={versionKindLabel(x.kind)}
              >
                <span className="history-num">v{x.number}</span>
                <span className="history-author">{x.authorLabel}</span>
                <time className="history-time" dateTime={x.createdAt}>
                  {relativeTime(x.createdAt, now)}
                </time>
                <span className="history-kind">{versionKindLabel(x.kind)}</span>
              </button>
            </li>
          ))}
        </ul>
      )}
      {q.hasNextPage && (
        <button type="button" className="tree-note-btn history-more" disabled={q.isFetchingNextPage} onClick={() => void q.fetchNextPage()}>
          Show older
        </button>
      )}
      {selected && !v.readOnly && (
        <div className="history-actions">
          <button
            type="button"
            className="btn-small-primary"
            disabled={v.restoring}
            onClick={() => void v.restore(selected.id, selected.number)}
            data-testid="history-restore"
          >
            {v.restoring ? 'Restoring…' : `Restore version ${selected.number}`}
          </button>
        </div>
      )}
    </aside>
  )
}

/** The Save status's "⌘S Save version" control and the History toggle. */
export function VersionControls({ v, disabled }: { v: Versioning; disabled?: boolean }) {
  return (
    <span className="version-controls">
      <span className="version-divider" aria-hidden="true" />
      {!v.readOnly && <button type="button" className="version-btn" onClick={() => void v.save()} disabled={disabled} aria-keyshortcuts="Meta+S Control+S" data-testid="save-version">
        <kbd>⌘S</kbd> Save version
      </button>}
      <button type="button" className="version-btn" aria-pressed={v.open} onClick={v.toggle} data-testid="history-toggle">
        History
      </button>
    </span>
  )
}
