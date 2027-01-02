import { DropdownMenu } from 'radix-ui'
import { useEffect, useRef, useState } from 'react'
import { ApiError, type VersionItemKind, type VersionJSON, type VersionPreviewJSON } from '../../data/client'
import { versionKindLabel } from '../../data/history'
import { useVersion, useVersions } from '../../data/historyHooks'
import { NucleusEditor } from '../../editor/Editor'
import type { EditorFiles } from '../../editor/files'
import type { Doc } from '../../editor/schema/model'
import type { EditorLinks } from '../../editor/links'
import { Button } from '../../ui/Button'
import { DateText } from '../../ui/DateText'
import { keepMovedFocus } from '../../ui/focus'
import { CheckIcon, ChevronDownIcon } from '../../ui/icons'
import { useEditorFilesFor } from '../files'
import { useEditorLinksFor } from '../links'
import { EXPIRED_COPY, type Versioning } from './useVersioning'
import { PageDiff, type DiffNames, type DiffSide } from './PageDiff'
import { Segmented } from '../../ui/Segmented'
import section from '../../ui/itemSection.module.css'
import menu from '../../ui/menu.module.css'
import notice from '../../ui/notice.module.css'
import styles from './VersionPreview.module.css'
import version from './versionText.module.css'

/** The item as it is now: what a version is compared with unless another is chosen. */
type Current = { name: string; tree: Doc; attributes: Record<string, unknown> }

type Props = { orgId: string; kind: VersionItemKind; itemId: string; v: Versioning; current: Current; names?: DiffNames }

const nameOf = (kind: VersionItemKind, attributes: Record<string, unknown>) => String((kind === 'page' ? attributes.name : attributes.title) ?? '')

/**
 * A selected version in the main column, with Restore and Back to current: it
 * opens as a diff against the current item (or another version), with a
 * Diff / Preview switch to read it instead. Where the list of versions stands
 * below the text, as on the phone, choosing one brings its preview into view and
 * "All versions" goes back to the list (FEN-284).
 */
export function VersionPreview(props: Props) {
  const { orgId, kind, itemId, v } = props
  const q = useVersion(orgId, kind, itemId, v.previewId ?? '')
  const data = q.data
  const { box, toList, backToList } = useListBelow(v, !!data)
  return (
    <section ref={box} className={styles.versionPreview} data-full-width="" tabIndex={-1} aria-label="Version preview" data-testid="version-preview">
      <div className={styles.versionBar}>
        <span className={styles.barText}>
          {data ? (
            <>
              Previewing <b className={version.versionNumber}>v{data.number}</b> · {data.authorLabel} · {versionKindLabel(data.kind)} · <DateText at={data.createdAt} exact />
            </>
          ) : (
            'Loading version…'
          )}
        </span>
        <span className={notice.noticeActions}>
          {data && !v.readOnly && (
            <Button kind="main" size="small" busy={v.restoring} busyLabel="Restoring…" onClick={() => void v.restore(data.id, data.number)} data-testid="preview-restore">
              Restore
            </Button>
          )}
          <Button ref={toList} size="small" className={styles.toList} onClick={backToList} data-testid="preview-versions">
            All versions
          </Button>
          <Button size="small" onClick={() => v.preview(null)} data-testid="preview-back">
            Back to current
          </Button>
        </span>
      </div>
      {q.isError &&
        (q.error instanceof ApiError && q.error.code === 'not_found' ? (
          <p className={section.sectionNote} data-testid="version-expired">
            {EXPIRED_COPY}
          </p>
        ) : (
          <p className={section.sectionNote}>
            Couldn’t load this version.{' '}
            <Button kind="quiet" size="small" onClick={() => void q.refetch()}>
              Retry
            </Button>
          </p>
        ))}
      {/* Keyed: each selected version opens on its diff with the current item. */}
      {data && <VersionBody key={data.id} {...props} data={data} />}
    </section>
  )
}

/** The way between a preview and the list of versions while that is below it: only then "All versions" (`toList`) shows. */
function useListBelow(v: Versioning, loaded: boolean) {
  const box = useRef<HTMLElement>(null)
  const toList = useRef<HTMLButtonElement>(null)
  const { previewId } = v
  // Again once it has loaded: the item's own title, above it, steps aside then.
  useEffect(() => {
    if (!box.current || !toList.current?.getClientRects().length) return
    box.current.focus({ preventScroll: true })
    box.current.scrollIntoView({ block: 'start' })
  }, [previewId, loaded])
  const backToList = () => {
    // The side panel may have been hidden since.
    v.setOpen(true)
    requestAnimationFrame(() => {
      const list = document.querySelector('[data-testid="history-panel"]')
      const row = list?.querySelector<HTMLElement>('[aria-pressed="true"]')
      row?.focus({ preventScroll: true })
      ;(row ?? list)?.scrollIntoView({ block: 'center' })
    })
  }
  return { box, toList, backToList }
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
      <div className={styles.versionTools}>
        <Segmented label="Show version as" value={view} segments={VIEWS} onChange={setView} />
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
            <h1 className={version.versionTitle} data-version-title="page" data-testid="preview-title">
              {name}
            </h1>
          ) : (
            <h2 className={version.versionTitle} data-version-title="issue" data-testid="preview-title">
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
  if (q.isError) return <p className={section.sectionNote}>This comparison version is no longer available.</p>
  if (!q.data) return <p className={section.sectionNote}>Loading comparison…</p>
  const [older, newer] = q.data.number < selected.number ? [q.data, selected] : [selected, q.data]
  return <PageDiff key={`${older.id}.${newer.id}`} kind={kind} older={side(kind, older)} newer={side(kind, newer)} names={names} links={links} files={files} />
}

const VIEWS = [
  { value: 'diff', label: 'Diff' },
  { value: 'preview', label: 'Preview' },
] as const
type View = (typeof VIEWS)[number]['value']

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
    <DropdownMenu.RadioItem key={id} value={id} className={`${menu.menuItem} ${styles.compareChoice}`}>
      <span>{text}</span>
      <DropdownMenu.ItemIndicator className={styles.chosenMark}>
        <CheckIcon size={14} />
      </DropdownMenu.ItemIndicator>
    </DropdownMenu.RadioItem>
  )
  return (
    <DropdownMenu.Root>
      <DropdownMenu.Trigger asChild>
        <Button size="small" className={styles.compareButton} aria-label={`Compare with: ${label}`}>
          Compare with <b>{label}</b>
          <ChevronDownIcon size={12} />
        </Button>
      </DropdownMenu.Trigger>
      <DropdownMenu.Portal>
        <DropdownMenu.Content className={menu.popup} onCloseAutoFocus={keepMovedFocus} align="start" sideOffset={4} collisionPadding={8}>
          <DropdownMenu.RadioGroup value={value || 'current'} onValueChange={(id) => onChange(id === 'current' ? '' : id)}>
            {item('current', 'Current')}
            {versions.map((x) => item(x.id, `Version ${x.number}`))}
          </DropdownMenu.RadioGroup>
          {more && (
            <DropdownMenu.Item
              className={menu.menuItem}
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
