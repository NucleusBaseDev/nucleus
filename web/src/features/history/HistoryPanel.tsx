import { useEffect, useState } from 'react'
import type { VersionItemKind } from '../../data/client'
import { relativeTime, versionKindLabel } from '../../data/history'
import { useVersions } from '../../data/historyHooks'
import type { Versioning } from './useVersioning'
import { Kbd } from '../../ui/Kbd'
import section from '../../ui/itemSection.module.css'
import button from '../../ui/button.module.css'
import styles from './HistoryPanel.module.css'
import version from './versionText.module.css'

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
    <aside className={styles.history} aria-labelledby="history-label" data-testid="history-panel">
      <div className={styles.historyHead}>
        <h2 className={styles.historyLabel} id="history-label">
          History
        </h2>
        <button type="button" className={button.quietButton} onClick={v.toggle} data-testid="history-close">
          Close
        </button>
      </div>
      {q.isPending && <p className={section.sectionNote}>Loading…</p>}
      {q.isError && <p className={section.sectionNote}>History could not be loaded.</p>}
      {q.data && versions.length === 0 && (
        <p className={section.sectionNote} data-testid="history-empty">
          No saved versions yet. <Kbd>⌘S</Kbd> saves one.
        </p>
      )}
      {versions.length > 0 && (
        <ul className={styles.versions} aria-label="Versions">
          {versions.map((x) => (
            <li key={x.id}>
              <button
                type="button"
                className={styles.versionRow}
                data-focus-ring="inset"
                aria-pressed={x.id === v.previewId}
                onClick={() => v.preview(x.id === v.previewId ? null : x.id)}
                data-testid="history-row"
                title={versionKindLabel(x.kind)}
              >
                <span className={version.versionNumber}>v{x.number}</span>
                <span className={styles.versionAuthor}>{x.authorLabel}</span>
                <time className={styles.versionTime} dateTime={x.createdAt}>
                  {relativeTime(x.createdAt, now)}
                </time>
                <span className={styles.versionKind}>{versionKindLabel(x.kind)}</span>
              </button>
            </li>
          ))}
        </ul>
      )}
      {q.hasNextPage && (
        <button type="button" className={`${button.quietButton} ${styles.showOlder}`} disabled={q.isFetchingNextPage} onClick={() => void q.fetchNextPage()}>
          Show older
        </button>
      )}
      {selected && !v.readOnly && (
        <div className={styles.panelActions}>
          <button
            type="button"
            className={button.smallPrimary}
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
