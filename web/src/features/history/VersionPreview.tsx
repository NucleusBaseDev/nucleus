import { DropdownMenu } from 'radix-ui'
import { useState, type KeyboardEvent } from 'react'
import { ApiError, type VersionItemKind, type VersionJSON, type VersionPreviewJSON } from '../../data/client'
import { relativeTime, versionKindLabel } from '../../data/history'
import { useVersion, useVersions } from '../../data/historyHooks'
import { NucleusEditor } from '../../editor/Editor'
import type { EditorFiles } from '../../editor/files'
import type { Doc } from '../../editor/schema/model'
import type { EditorLinks } from '../../editor/links'
import { CheckIcon, ChevronDownIcon } from '../../ui/icons'
import { useEditorFilesFor } from '../files/editorFiles'
import { useEditorLinksFor } from '../links/editorLinks'
import { EXPIRED_COPY, type Versioning } from './useVersioning'
import { PageDiff, type DiffNames, type DiffSide } from './PageDiff'

/** The item as it is now: what a version is compared with unless another is chosen. */
type Current = { name: string; tree: Doc; attributes: Record<string, unknown> }

type Props = { orgId: string; kind: VersionItemKind; itemId: string; v: Versioning; current: Current; names?: DiffNames }

const nameOf = (kind: VersionItemKind, attributes: Record<string, unknown>) => String((kind === 'page' ? attributes.name : attributes.title) ?? '')

/**
 * A selected version in the main column, with Restore and Back to current: it
 * opens as a diff against the current item (or another version), with a
 * Diff / Preview switch to read it instead.
 */
export function VersionPreview(props: Props) {
  const { orgId, kind, itemId, v } = props
  const q = useVersion(orgId, kind, itemId, v.previewId ?? '')
  const data = q.data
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
          {data && !v.readOnly && (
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
      {/* Keyed: each selected version opens on its diff with the current item. */}
      {data && <VersionBody key={data.id} {...props} data={data} />}
    </section>
  )
}

function VersionBody({ orgId, kind, itemId, current, names, data }: Props & { data: VersionPreviewJSON }) {
  const [view, setView] = useState<View>('diff')
  const [compareId, setCompareId] = useState('')
  // The comparison's chips read as they do on the page.
  const links = useEditorLinksFor(orgId)
  // Its images and attachments load through the item (a retained version references them).
  const files = useEditorFilesFor(orgId, { kind, id: itemId }, false)
  const list = useVersions(orgId, kind, itemId)
  const others = (list.data?.pages.flatMap((p) => p.versions) ?? []).filter((x) => x.id !== data.id)
  const name = nameOf(kind, data.attributes)
  return (
    <>
      <div className="version-tools">
        <ViewSwitch view={view} onChange={setView} />
        {view === 'diff' && (
          <CompareMenu
            versions={others}
            value={compareId}
            onChange={setCompareId}
            more={list.hasNextPage ? { loading: list.isFetchingNextPage, load: () => void list.fetchNextPage() } : undefined}
          />
        )}
      </div>
      {view === 'preview' ? (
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
          <NucleusEditor initial={data.tree as Doc} label={`Version ${data.number}, read only`} files={files} readOnly />
        </>
      ) : compareId ? (
        <Comparison key={compareId} orgId={orgId} kind={kind} itemId={itemId} selected={data} compareId={compareId} names={names} links={links} files={files} />
      ) : (
        <PageDiff kind={kind} older={side(kind, data)} newer={{ label: 'Current', ...current }} names={names} links={links} files={files} />
      )}
    </>
  )
}

const side = (kind: VersionItemKind, v: VersionPreviewJSON): DiffSide => ({
  label: `Version ${v.number}`,
  name: nameOf(kind, v.attributes),
  tree: v.tree as Doc,
  attributes: v.attributes,
})

/** The selected version against another one, the older of the two first. */
function Comparison({
  orgId,
  kind,
  itemId,
  selected,
  compareId,
  names,
  links,
  files,
}: {
  orgId: string
  kind: VersionItemKind
  itemId: string
  selected: VersionPreviewJSON
  compareId: string
  names?: DiffNames
  links: EditorLinks
  files?: EditorFiles
}) {
  const q = useVersion(orgId, kind, itemId, compareId)
  if (q.isError) return <p className="history-note">This comparison version is no longer available.</p>
  if (!q.data) return <p className="history-note">Loading comparison…</p>
  const [older, newer] = q.data.number < selected.number ? [q.data, selected] : [selected, q.data]
  return <PageDiff key={`${older.id}.${newer.id}`} kind={kind} older={side(kind, older)} newer={side(kind, newer)} names={names} links={links} files={files} />
}

const VIEWS = [
  { value: 'diff', label: 'Diff' },
  { value: 'preview', label: 'Preview' },
] as const
type View = (typeof VIEWS)[number]['value']

/** The Diff / Preview segmented control: a radio group with one tab stop; arrows move the choice. */
function ViewSwitch({ view, onChange }: { view: View; onChange: (v: View) => void }) {
  const onKey = (e: KeyboardEvent<HTMLDivElement>) => {
    if (!['ArrowRight', 'ArrowDown', 'ArrowLeft', 'ArrowUp'].includes(e.key)) return
    e.preventDefault()
    const next = view === 'diff' ? 'preview' : 'diff'
    onChange(next)
    e.currentTarget.querySelector<HTMLButtonElement>(`[data-value="${next}"]`)?.focus()
  }
  return (
    <div className="view-switch" role="radiogroup" aria-label="Show version as" onKeyDown={onKey}>
      {VIEWS.map((o) => (
        <button key={o.value} type="button" role="radio" aria-checked={view === o.value} tabIndex={view === o.value ? 0 : -1} data-value={o.value} onClick={() => onChange(o.value)}>
          {o.label}
        </button>
      ))}
    </div>
  )
}

/** "Compare with": Current or another version; older ones load on request, the menu staying open. */
function CompareMenu({
  versions,
  value,
  onChange,
  more,
}: {
  versions: VersionJSON[]
  value: string
  onChange: (id: string) => void
  more?: { loading: boolean; load: () => void }
}) {
  const chosen = versions.find((x) => x.id === value)
  const label = chosen ? `Version ${chosen.number}` : 'Current'
  const item = (id: string, text: string) => (
    <DropdownMenu.RadioItem key={id} value={id} className="menu-item compare-item">
      <span>{text}</span>
      <DropdownMenu.ItemIndicator className="compare-check">
        <CheckIcon size={14} />
      </DropdownMenu.ItemIndicator>
    </DropdownMenu.RadioItem>
  )
  return (
    <DropdownMenu.Root>
      <DropdownMenu.Trigger className="btn-ghost btn-small compare-trigger" aria-label={`Compare with: ${label}`}>
        Compare with <b>{label}</b>
        <ChevronDownIcon size={12} />
      </DropdownMenu.Trigger>
      <DropdownMenu.Portal>
        <DropdownMenu.Content className="menu compare-menu" align="start" sideOffset={4} collisionPadding={8}>
          <DropdownMenu.RadioGroup value={value || 'current'} onValueChange={(id) => onChange(id === 'current' ? '' : id)}>
            {item('current', 'Current')}
            {versions.map((x) => item(x.id, `Version ${x.number}`))}
          </DropdownMenu.RadioGroup>
          {more && (
            <DropdownMenu.Item
              className="menu-item"
              disabled={more.loading}
              onSelect={(e) => {
                e.preventDefault()
                more.load()
              }}
            >
              {more.loading ? 'Loading older versions…' : 'Load older versions'}
            </DropdownMenu.Item>
          )}
        </DropdownMenu.Content>
      </DropdownMenu.Portal>
    </DropdownMenu.Root>
  )
}
