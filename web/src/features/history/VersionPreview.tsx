import { ApiError, type VersionItemKind } from '../../data/client'
import { relativeTime, versionKindLabel } from '../../data/history'
import { useState } from 'react'
import { docText } from '../../data/kb'
import { useVersion, useVersions } from '../../data/historyHooks'
import { NucleusEditor } from '../../editor/Editor'
import type { Doc } from '../../editor/schema/model'
import { describeStructure, diffLines, formattingChanges } from './versionDiff'
import { EXPIRED_COPY, type Versioning } from './useVersioning'

/** A version previewed read-only in the main column, with Restore and Back to current. */
export function VersionPreview({ orgId, kind, itemId, v, current }: { orgId: string; kind: VersionItemKind; itemId: string; v: Versioning; current: { name: string; tree: Doc; attributes: Record<string, unknown> } }) {
  const [compareId, setCompareId] = useState('')
  const versionList = useVersions(orgId, kind, itemId)
  const versions = versionList.data?.pages.flatMap((p) => p.versions) ?? []
  const id = v.previewId ?? ''
  const comparison = compareId === id ? '' : compareId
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
          <label>Compare with{' '}
            <select value={comparison} onChange={(e) => setCompareId(e.target.value)} aria-label="Compare with">
              <option value="">Current</option>
              {versions.filter((x) => x.id !== id).map((x) => <option key={x.id} value={x.id}>Version {x.number}</option>)}
            </select>
          </label>
          {versionList.hasNextPage && <button type="button" className="tree-note-btn" disabled={versionList.isFetchingNextPage} onClick={() => void versionList.fetchNextPage()}>Load older comparison versions</button>}
          {comparison ? <VersionComparison orgId={orgId} kind={kind} itemId={itemId} compareId={comparison} name={name} tree={data.tree as Doc} attributes={data.attributes} /> : <Diff beforeName={name} before={data.tree as Doc} beforeAttrs={data.attributes} afterName={current.name} after={current.tree} afterAttrs={current.attributes} />}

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

function VersionComparison({ orgId, kind, itemId, compareId, name, tree, attributes }: { orgId: string; kind: VersionItemKind; itemId: string; compareId: string; name: string; tree: Doc; attributes: Record<string, unknown> }) {
  const q = useVersion(orgId, kind, itemId, compareId)
  if (q.isError) return <p className="history-note">This comparison version is no longer available.</p>
  if (!q.data) return <p className="history-note">Loading comparison…</p>
  const other = String((kind === 'page' ? q.data.attributes.name : q.data.attributes.title) ?? '')
  return <Diff beforeName={name} before={tree} beforeAttrs={attributes} afterName={other} after={q.data.tree as Doc} afterAttrs={q.data.attributes} />
}

export function Diff({ beforeName, before, beforeAttrs, afterName, after, afterAttrs }: { beforeName: string; before: Doc; beforeAttrs: Record<string, unknown>; afterName: string; after: Doc; afterAttrs: Record<string, unknown> }) {
  const a = docText(before).split('\n'), b = docText(after).split('\n')
  const rows = diffLines(a, b)
  const removed = rows.filter((row) => row.kind === 'removed')
  const added = rows.filter((row) => row.kind === 'added')
  const changedFields = [...new Set([...Object.keys(beforeAttrs), ...Object.keys(afterAttrs)])].filter((key) => key !== 'name' && key !== 'title' && JSON.stringify(beforeAttrs[key]) !== JSON.stringify(afterAttrs[key]))
  const formatting = formattingChanges(before.content, after.content)
  const formatChanged = formatting.length > 0
  const structureChanged = describeStructure(before.content) !== describeStructure(after.content)
  return <section className="version-diff" aria-label="Version differences">
    <h3>Differences</h3>
    {beforeName !== afterName && <><p><del>{beforeName}</del></p><p><ins>{afterName}</ins></p></>}
    {changedFields.map((key) => <p key={key}>{key}: <del>{String(beforeAttrs[key] ?? '—')}</del> → <ins>{String(afterAttrs[key] ?? '—')}</ins></p>)}
    {formatting.map((change, i) => <p key={`format${i}`}>Formatting on “{change.text}”: <del>{change.before || "plain text"}</del> → <ins>{change.after || "plain text"}</ins></p>)}
    {structureChanged && <p>Document structure changed.</p>}
    {rows.map((row, i) => <p key={i}>{row.kind === 'removed' ? <del>{row.text || '∅'}</del> : <ins>{row.text || '∅'}</ins>}</p>)}
    {beforeName === afterName && changedFields.length === 0 && !structureChanged && !formatChanged && removed.length === 0 && added.length === 0 && <p>No differences.</p>}
  </section>
}
