import { ApiError, type VersionItemKind } from '../../data/client'
import { relativeTime, versionKindLabel } from '../../data/history'
import { useVersion } from '../../data/historyHooks'
import { NucleusEditor } from '../../editor/Editor'
import type { Doc } from '../../editor/schema/model'
import { EXPIRED_COPY, type Versioning } from './useVersioning'

/** A version previewed read-only in the main column, with Restore and Back to current. */
export function VersionPreview({ orgId, kind, itemId, v }: { orgId: string; kind: VersionItemKind; itemId: string; v: Versioning }) {
  const id = v.previewId ?? ''
  const q = useVersion(orgId, kind, itemId, id)
  const data = q.data
  const name = data ? String((kind === 'page' ? data.attributes.name : data.attributes.title) ?? '') : ''
  return (
    <section className="version-preview" aria-label="Version preview" data-testid="version-preview">
      <div className="version-bar">
        <span className="version-bar-text">
          {data ? (
            <>
              Previewing <b className="history-num">v{data.number}</b> · {data.authorLabel} · {versionKindLabel(data.kind)} · {relativeTime(data.createdAt)}
            </>
          ) : (
            'Loading version…'
          )}
        </span>
        <span className="notice-actions">
          {data && (
            <button type="button" className="btn-small-primary" disabled={v.restoring} onClick={() => void v.restore(data.id, data.number)} data-testid="preview-restore">
              {v.restoring ? 'Restoring…' : 'Restore'}
            </button>
          )}
          <button type="button" className="btn-ghost btn-small" onClick={() => v.preview(null)} data-testid="preview-back">
            Back to current
          </button>
        </span>
      </div>
      {q.isError &&
        (q.error instanceof ApiError && q.error.code === 'not_found' ? (
          <p className="history-note" data-testid="version-expired">
            {EXPIRED_COPY}
          </p>
        ) : (
          <p className="history-note">
            Couldn’t load this version.{' '}
            <button type="button" className="tree-note-btn" onClick={() => void q.refetch()}>
              Retry
            </button>
          </p>
        ))}
      {data && (
        <>
          {kind === 'page' ? (
            <h1 className="version-title" data-testid="preview-title">
              {name}
            </h1>
          ) : (
            <h2 className="version-title version-title-issue" data-testid="preview-title">
              {name}
            </h2>
          )}
          <NucleusEditor key={data.id} initial={data.tree as Doc} label={`Version ${data.number}, read only`} readOnly />
        </>
      )}
    </section>
  )
}
