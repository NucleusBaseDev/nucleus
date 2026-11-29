import { Fragment, useMemo } from 'react'
import type { StatusCategory, VersionItemKind } from '../../data/client'
import { NucleusEditor } from '../../editor/Editor'
import type { EditorLinks } from '../../editor/links'
import type { Doc, DocNode } from '../../editor/schema/model'
import { FolderIcon } from '../../ui/icons'
import { StatusIcon } from '../../ui/StatusIcon'
import { countChanges, diffDocs, diffTokens, type ChangeKind, type Segment } from './docDiff'

/** The current names of the ids a version keeps; undefined for one that no longer exists. */
export type DiffNames = {
  status?: (id: string) => { name: string; category: StatusCategory } | undefined
  folder?: (id: string) => string | undefined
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

/** A status or folder as it was and as it is: two chips, never ids. */
function Field({ field, older, newer, names }: { field: 'statusId' | 'folderId'; older: unknown; newer: unknown; names: DiffNames }) {
  const label = field === 'statusId' ? 'Status' : 'Folder'
  const chip = (kind: 'removed' | 'added', value: unknown) => {
    const id = typeof value === 'string' ? value : ''
    const status = field === 'statusId' ? names.status?.(id) : undefined
    const text = (field === 'statusId' ? status?.name : names.folder?.(id)) ?? `Unknown ${label.toLowerCase()}`
    const Tag = TAGS[kind]
    return (
      <span className="diff-chip" data-kind={kind}>
        {field === 'folderId' ? <FolderIcon size={14} /> : status && <StatusIcon category={status.category} label={null} size={14} />}
        <span className="sr-only">{kind === 'removed' ? 'Removed' : 'Added'}: </span>
        <Tag>{text}</Tag>
      </span>
    )
  }
  return (
    <p className="diff-field">
      <span className="diff-field-label">{label}</span>
      {chip('removed', older)}
      <span aria-hidden="true">→</span>
      {chip('added', newer)}
    </p>
  )
}

/**
 * What changed from the older side to the newer, shown on the whole page: the
 * count, the title, status and folder, then the body as it normally reads with
 * removed text struck through, added text underlined and formatting changes
 * named.
 */
export function PageDiff({ kind, older, newer, names = {}, links }: { kind: VersionItemKind; older: DiffSide; newer: DiffSide; names?: DiffNames; links?: EditorLinks }) {
  // The editor reads its tree once: a new comparison (the item as it is now may still move) gets a new one.
  const body = useMemo(() => ({ ...diffDocs(older.tree, newer.tree), key: ++drawn }), [older.tree, newer.tree])
  const title = titleRuns(older.name, newer.name)
  const fields = [...new Set([...Object.keys(older.attributes), ...Object.keys(newer.attributes)])].filter(
    (key) => key !== 'name' && key !== 'title' && JSON.stringify(older.attributes[key]) !== JSON.stringify(newer.attributes[key]),
  )
  const counts = countChanges([
    ...body.marks,
    ...title.flatMap((run) => (run.kind === 'same' ? [] : [{ kind: run.kind }])),
    ...fields.map(() => ({ kind: 'changed' as const })),
  ])
  const kinds = (Object.keys(COUNTED) as ChangeKind[]).filter((k) => counts[k])
  const Heading = kind === 'page' ? 'h1' : 'h2'
  return (
    <section className="version-diff" aria-label="Version differences">
      <p className="diff-summary">
        <span>
          Changes from {older.label} to {newer.label}
        </span>
        {kinds.map((k) => (
          <span key={k} className="diff-count" data-kind={k}>
            {counts[k]} {COUNTED[k]}
          </span>
        ))}
        {!kinds.length && <span>No differences.</span>}
      </p>
      <Heading className={kind === 'page' ? 'version-title' : 'version-title version-title-issue'} data-testid="diff-title">
        {title.map((run, i) => {
          const Tag = TAGS[run.kind]
          return (
            <Fragment key={i}>
              {(run.kind === 'added' || run.kind === 'removed') && <span className="sr-only"> ({run.kind === 'added' ? 'Added' : 'Removed'}) </span>}
              <Tag className={run.kind === 'same' ? undefined : `diff-${run.kind}`}>{run.text}</Tag>
            </Fragment>
          )
        })}
      </Heading>
      {fields.map((key) =>
        key === 'statusId' || key === 'folderId' ? (
          <Field key={key} field={key} older={older.attributes[key]} newer={newer.attributes[key]} names={names} />
        ) : (
          <p className="diff-field" key={key}>
            Another detail changed.
          </p>
        ),
      )}
      {body.content.length > 0 && (
        <NucleusEditor key={body.key} initial={{ schemaVersion: older.tree.schemaVersion, content: body.content }} label={`Changes from ${older.label} to ${newer.label}`} diff={body.marks} links={links} readOnly />
      )}
    </section>
  )
}
