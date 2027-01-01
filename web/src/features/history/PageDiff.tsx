import { Fragment, useMemo, type ReactNode } from 'react'
import { PRIORITY_NAME, type Priority, type StatusCategory, type VersionItemKind } from '../../data/client'
import { NucleusEditor } from '../../editor/Editor'
import type { EditorFiles } from '../../editor/files'
import type { EditorLinks } from '../../editor/links'
import type { Doc, DocNode } from '../../editor/schema/model'
import { DateText } from '../../ui/DateText'
import { FolderIcon } from '../../ui/icons'
import { PriorityIcon } from '../../ui/PriorityIcon'
import { StatusIcon } from '../../ui/StatusIcon'
import { countChanges, diffDocs, diffTokens, type ChangeKind, type Segment } from './docDiff'
import srOnly from '../../ui/srOnly.module.css'
import styles from './PageDiff.module.css'
import version from './versionText.module.css'

/** The current names of the ids a version keeps; undefined for one that no longer exists. */
export type DiffNames = {
  status?: (id: string) => { name: string; category: StatusCategory } | undefined
  folder?: (id: string) => string | undefined
  type?: (id: string) => string | undefined
  assignee?: (id: string) => string | undefined
  label?: (id: string) => string | undefined
  /** An issue's parent, by key and title. */
  parent?: (id: string) => string | undefined
  /** A custom attribute's name, and a value of it in words (BEN-46). */
  attribute?: (id: string) => string | undefined
  attributeValue?: (id: string, value: unknown) => ReactNode
}

/** One side of a comparison. */
export type DiffSide = { label: string; name: string; tree: Doc; attributes: Record<string, unknown> }

const COUNTED: Record<ChangeKind, string> = { added: 'added', removed: 'removed', formatted: 'formatted', changed: 'changed' }

let drawn = 0

const textNodes = (text: string): DocNode[] => (text ? [{ type: 'text', text }] : [])

/** A title as runs of one kind. */
function titleRuns(older: string, newer: string) {
  const runs: { kind: Segment['kind']; text: string }[] = []
  for (const s of diffTokens(textNodes(older), textNodes(newer))) {
    const last = runs[runs.length - 1]
    if (last?.kind === s.kind) last.text += s.token.text ?? ''
    else runs.push({ kind: s.kind, text: s.token.text ?? '' })
  }
  return runs
}

const TAGS = { same: 'span', formatted: 'span', added: 'ins', removed: 'del' } as const

/** The attributes shown as chips, with their labels. */
const FIELDS = {
  statusId: 'Status', folderId: 'Folder', typeId: 'Type', priority: 'Priority', assigneeId: 'Assignee', labelIds: 'Labels', dueDate: 'Due date', parentId: 'Parent',
} as const
type ChipField = keyof typeof FIELDS
const isChipField = (key: string): key is ChipField => key in FIELDS

/** An assignee, labels, due date or parent in words: never ids; empty values and deleted ones named as such. */
function words(field: 'assigneeId' | 'labelIds' | 'dueDate' | 'parentId', value: unknown, names: DiffNames): ReactNode {
  if (field === 'labelIds') {
    const ids = Array.isArray(value) ? value.filter((x): x is string => typeof x === 'string') : []
    return ids.length ? ids.map((id) => names.label?.(id) ?? 'Deleted label').join(', ') : 'No labels'
  }
  const v = typeof value === 'string' ? value : ''
  if (field === 'assigneeId') return v ? (names.assignee?.(v) ?? 'Former member') : 'Unassigned'
  if (field === 'parentId') return v ? (names.parent?.(v) ?? 'Deleted issue') : 'No parent'
  return v ? <DateText date={v} exact /> : 'No due date'
}

/** An attribute as it was and as it is: two chips, never ids. */
function Field({ field, older, newer, names }: { field: ChipField; older: unknown; newer: unknown; names: DiffNames }) {
  const label = FIELDS[field]
  const chip = (kind: 'removed' | 'added', value: unknown) => {
    const id = typeof value === 'string' ? value : ''
    const status = field === 'statusId' ? names.status?.(id) : undefined
    const priority = field === 'priority' && id in PRIORITY_NAME ? (id as Priority) : undefined
    const text =
      (field === 'assigneeId' || field === 'labelIds' || field === 'dueDate' || field === 'parentId' ? words(field, value, names) : undefined) ??
      (field === 'statusId' ? status?.name : field === 'folderId' ? names.folder?.(id) : field === 'typeId' ? names.type?.(id) : priority && PRIORITY_NAME[priority]) ??
      `Unknown ${label.toLowerCase()}`
    const Tag = TAGS[kind]
    return (
      <span className={styles.diffChip} data-testid="diff-chip" data-kind={kind}>
        {field === 'folderId' && <FolderIcon size={14} />}
        {status && <StatusIcon category={status.category} label={null} size={14} />}
        {priority && <PriorityIcon priority={priority} label={null} size={14} />}
        <span className={srOnly.srOnly}>{kind === 'removed' ? 'Removed' : 'Added'}: </span>
        <Tag>{text}</Tag>
      </span>
    )
  }
  return (
    <p className={styles.diffField} data-testid="diff-field">
      <span className={styles.fieldLabel}>{label}</span>
      {chip('removed', older)}
      <span aria-hidden="true">→</span>
      {chip('added', newer)}
    </p>
  )
}

/** The custom attributes that differ, by attribute: a value as it was and as it is. */
function CustomFields({ older, newer, names }: { older: unknown; newer: unknown; names: DiffNames }) {
  const a = (older ?? {}) as Record<string, unknown>
  const b = (newer ?? {}) as Record<string, unknown>
  const ids = [...new Set([...Object.keys(a), ...Object.keys(b)])].filter((id) => JSON.stringify(a[id]) !== JSON.stringify(b[id]))
  const text = (id: string, v: unknown) => (v === undefined || v === null || v === '' ? 'None' : (names.attributeValue?.(id, v) ?? String(v)))
  return (
    <>
      {ids.map((id) => (
        <p className={styles.diffField} data-testid="diff-field" key={id}>
          <span className={styles.fieldLabel}>{names.attribute?.(id) ?? 'Deleted attribute'}</span>
          <span className={styles.diffChip} data-testid="diff-chip" data-kind="removed">
            <span className={srOnly.srOnly}>Removed: </span>
            <del>{text(id, a[id])}</del>
          </span>
          <span aria-hidden="true">→</span>
          <span className={styles.diffChip} data-testid="diff-chip" data-kind="added">
            <span className={srOnly.srOnly}>Added: </span>
            <ins>{text(id, b[id])}</ins>
          </span>
        </p>
      ))}
    </>
  )
}

/**
 * What changed from the older side to the newer, shown on the whole page: the
 * count, the title, status, type, priority and folder, then the body as it normally reads with
 * removed text struck through, added text underlined and formatting changes
 * named.
 */
export function PageDiff({
  kind,
  older,
  newer,
  names = {},
  links,
  files,
}: {
  kind: VersionItemKind
  older: DiffSide
  newer: DiffSide
  names?: DiffNames
  links?: EditorLinks
  files?: EditorFiles
}) {
  // The editor reads its tree once: a new comparison (the item as it is now may still move) gets a new one.
  const body = useMemo(() => ({ ...diffDocs(older.tree, newer.tree), key: ++drawn }), [older.tree, newer.tree])
  const title = titleRuns(older.name, newer.name)
  const fields = [...new Set([...Object.keys(older.attributes), ...Object.keys(newer.attributes)])].filter(
    // A version saved before an attribute was kept (an issue's type and priority) has no value to compare.
    (key) => key !== 'name' && key !== 'title' && key in older.attributes && key in newer.attributes && JSON.stringify(older.attributes[key]) !== JSON.stringify(newer.attributes[key]),
  )
  const counts = countChanges([
    ...body.marks,
    ...title.flatMap((run) => (run.kind === 'same' ? [] : [{ kind: run.kind }])),
    ...fields.map(() => ({ kind: 'changed' as const })),
  ])
  const kinds = (Object.keys(COUNTED) as ChangeKind[]).filter((k) => counts[k])
  const Heading = kind === 'page' ? 'h1' : 'h2'
  return (
    <section className={styles.versionDiff} data-full-width="" aria-label="Version differences">
      <p className={styles.diffSummary}>
        <span>
          Changes from {older.label} to {newer.label}
        </span>
        {kinds.map((k) => (
          <span key={k} className={styles.diffCount} data-kind={k}>
            {counts[k]} {COUNTED[k]}
          </span>
        ))}
        {!kinds.length && <span>No differences.</span>}
      </p>
      <Heading className={`${version.versionTitle} ${styles.diffTitle}`} data-version-title={kind} data-testid="diff-title">
        {title.map((run, i) => {
          const Tag = TAGS[run.kind]
          return (
            <Fragment key={i}>
              {(run.kind === 'added' || run.kind === 'removed') && <span className={srOnly.srOnly}> ({run.kind === 'added' ? 'Added' : 'Removed'}) </span>}
              <Tag>{run.text}</Tag>
            </Fragment>
          )
        })}
      </Heading>
      {fields.map((key) =>
        isChipField(key) ? (
          <Field key={key} field={key} older={older.attributes[key]} newer={newer.attributes[key]} names={names} />
        ) : key === 'custom' ? (
          <CustomFields key={key} older={older.attributes.custom} newer={newer.attributes.custom} names={names} />
        ) : (
          <p className={styles.diffField} data-testid="diff-field" key={key}>
            Another detail changed.
          </p>
        ),
      )}
      {body.content.length > 0 && (
        <NucleusEditor key={body.key} initial={{ schemaVersion: older.tree.schemaVersion, content: body.content }} label={`Changes from ${older.label} to ${newer.label}`} diff={body.marks} links={links} files={files} readOnly />
      )}
    </section>
  )
}
