import { useEffect, useRef, useState } from 'react'
import { docText } from '../../data/kb'
import type { Doc } from '../../editor/schema/model'
import { collapseUnchanged, describeStructure, formattingChanges, unifiedDiff, type DiffRow } from './versionDiff'

/** The current names of the ids a version keeps; undefined for one that no longer exists. */
export type DiffNames = {
  status?: (id: string) => string | undefined
  folder?: (id: string) => string | undefined
}

/** The attributes a comparison lists by name. Ids are never shown. */
const FIELDS: Record<string, { label: string; name: keyof DiffNames; unknown: string }> = {
  statusId: { label: 'Status', name: 'status', unknown: 'Unknown status' },
  folderId: { label: 'Folder', name: 'folder', unknown: 'Unknown folder' },
}

// The older side is "−", the newer "+": a glyph and a spoken word, not color alone.
const SIDES = { removed: { mark: '−', word: 'Removed' }, added: { mark: '+', word: 'Added' } } as const

/** A changed value on one side: its mark, its spoken side and the text as deleted or inserted. */
function Value({ side, text }: { side: keyof typeof SIDES; text: string }) {
  const Tag = side === 'removed' ? 'del' : 'ins'
  return (
    <span className="diff-value" data-kind={side}>
      <span className="diff-mark" aria-hidden="true">
        {SIDES[side].mark}
      </span>
      <span className="sr-only">{SIDES[side].word}: </span>
      <Tag>{text}</Tag>
    </span>
  )
}

function Line({ row }: { row: DiffRow }) {
  const Tag = row.kind === 'removed' ? 'del' : row.kind === 'added' ? 'ins' : 'span'
  return (
    <li className="diff-line" data-kind={row.kind}>
      <span className="diff-mark" aria-hidden="true">
        {row.kind === 'same' ? '' : SIDES[row.kind].mark}
      </span>
      {row.kind !== 'same' && <span className="sr-only">{SIDES[row.kind].word}: </span>}
      <Tag className="diff-text">{row.text}</Tag>
    </li>
  )
}

/** The text as one column of lines; unchanged runs away from the changes open on request. */
function Lines({ rows }: { rows: DiffRow[] }) {
  const [open, setOpen] = useState<ReadonlySet<number>>(new Set())
  const list = useRef<HTMLOListElement>(null)
  // The button goes when its lines show: focus moves to the first of them.
  const revealed = useRef<number | null>(null)
  useEffect(() => {
    if (revealed.current === null) return
    list.current?.querySelector<HTMLElement>(`[data-run="${revealed.current}"]`)?.focus()
    revealed.current = null
  }, [open])
  return (
    <ol className="diff-lines" aria-label="Changed lines" ref={list}>
      {collapseUnchanged(rows).map((run, i) => {
        if (run.collapsed && !open.has(i)) {
          return (
            <li key={i} className="diff-gap">
              <button
                type="button"
                className="diff-more"
                onClick={() => {
                  revealed.current = i
                  setOpen((o) => new Set(o).add(i))
                }}
              >
                Show {run.rows.length} unchanged {run.rows.length === 1 ? 'line' : 'lines'}
              </button>
            </li>
          )
        }
        return run.rows.map((row, j) =>
          run.collapsed && j === 0 ? (
            <li key={`${i}.${j}`} className="diff-line" data-kind="same" data-run={i} tabIndex={-1}>
              <span className="diff-mark" aria-hidden="true" />
              <span className="diff-text">{row.text}</span>
            </li>
          ) : (
            <Line key={`${i}.${j}`} row={row} />
          ),
        )
      })}
    </ol>
  )
}

/**
 * What changed from the older side (`before`) to the newer (`after`): title or
 * name, status and folder by name, formatting and structure, then the text as
 * a one-column diff.
 */
export function Diff({
  beforeName,
  before,
  beforeAttrs,
  afterName,
  after,
  afterAttrs,
  nameLabel = 'Name',
  names = {},
  beforeLabel,
  afterLabel,
}: {
  beforeName: string
  before: Doc
  beforeAttrs: Record<string, unknown>
  afterName: string
  after: Doc
  afterAttrs: Record<string, unknown>
  nameLabel?: 'Name' | 'Title'
  names?: DiffNames
  beforeLabel?: string
  afterLabel?: string
}) {
  const rows = unifiedDiff(docText(before).split('\n'), docText(after).split('\n'))
  const textChanged = rows.some((row) => row.kind !== 'same')
  const changedFields = [...new Set([...Object.keys(beforeAttrs), ...Object.keys(afterAttrs)])].filter(
    (key) => key !== 'name' && key !== 'title' && JSON.stringify(beforeAttrs[key]) !== JSON.stringify(afterAttrs[key]),
  )
  const formatting = formattingChanges(before.content, after.content)
  const structureChanged = describeStructure(before.content) !== describeStructure(after.content)
  const same = beforeName === afterName && !changedFields.length && !formatting.length && !structureChanged && !textChanged
  const named = (key: string, value: unknown) => {
    const field = FIELDS[key]
    return (typeof value === 'string' ? names[field.name]?.(value) : undefined) ?? field.unknown
  }
  return (
    <section className="version-diff" aria-label="Version differences">
      {beforeLabel && afterLabel && (
        <p className="diff-legend">
          <span className="diff-value" data-kind="removed">
            <span className="diff-mark" aria-hidden="true">
              −
            </span>
            Older: {beforeLabel}
          </span>
          <span className="diff-value" data-kind="added">
            <span className="diff-mark" aria-hidden="true">
              +
            </span>
            Newer: {afterLabel}
          </span>
        </p>
      )}
      {beforeName !== afterName && (
        <p className="diff-field">
          <span className="diff-field-label">{nameLabel}</span>
          <Value side="removed" text={beforeName} />
          <span aria-hidden="true">→</span>
          <Value side="added" text={afterName} />
        </p>
      )}
      {changedFields.map((key) =>
        FIELDS[key] ? (
          <p className="diff-field" key={key}>
            <span className="diff-field-label">{FIELDS[key].label}</span>
            <Value side="removed" text={named(key, beforeAttrs[key])} />
            <span aria-hidden="true">→</span>
            <Value side="added" text={named(key, afterAttrs[key])} />
          </p>
        ) : (
          <p className="diff-field" key={key}>
            Another detail changed.
          </p>
        ),
      )}
      {formatting.map((change, i) => (
        <p className="diff-field" key={`format${i}`}>
          <span>Formatting on “{change.text}”:</span>
          <Value side="removed" text={change.before || 'plain text'} />
          <span aria-hidden="true">→</span>
          <Value side="added" text={change.after || 'plain text'} />
        </p>
      ))}
      {structureChanged && <p className="diff-field">Document structure changed.</p>}
      {textChanged && <Lines rows={rows} />}
      {same && <p className="diff-field">No differences.</p>}
    </section>
  )
}
