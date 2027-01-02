import { Fragment, type ReactNode } from 'react'
import { useKbContext } from '../../../data/kbContext'
import { useSingleKeysOn } from '../../../data/preferences'
import type { AttributesProps } from './attributeTrigger'
import { customFields, issueFields, type IssueField } from './issueFields'
import { StatusStep } from './StatusStep'
import type { FieldError } from './useAttributeEdits'
import { useFoldedFields, type Folds } from './useFoldedFields'
import { useScrollEdges } from './useScrollEdges'
import { ChevronRightIcon } from '../../../ui/icons'
import { Kbd } from '../../../ui/Kbd'
import rowNote from '../../../ui/rowNote.module.css'
import styles from './Attributes.module.css'

type Shown = AttributesProps & {
  error: FieldError | null
  /** The server has the issue. */
  confirmed: boolean
}

/** With what the fields remember while the issue is open. */
type Fields = Shown & { folds: Folds }

/** The attributes as the side panel's rows, the empty ones folded, with a hint of their keys. */
export function AttributeSidebar({ error, folds, ...props }: Fields) {
  const { orgId } = useKbContext()
  const singleKeys = useSingleKeysOn()
  const { canEdit, picker } = props
  const fields = [...issueFields({ ...props, chips: false, singleKeys }), ...customFields({ ...props, orgId })]
  const fold = useFoldedFields(fields, picker, canEdit, folds)
  return (
    <div className={styles.attrs}>
      <Folding {...fold} chips={false} />
      {canEdit && singleKeys && (
        <p className={styles.hint} data-testid="attr-hint" aria-hidden="true">
          <span>Click or press</span> <Kbd>S</Kbd> <Kbd>P</Kbd> <Kbd>A</Kbd> <Kbd>T</Kbd> <Kbd>L</Kbd> <Kbd>D</Kbd> <span>to change</span>
        </p>
      )}
      <ErrorNote error={error} />
    </div>
  )
}

/**
 * The fields, then the line that folds the empty ones, then those while it is
 * open. One list with keys: a field that moves in it keeps the focus.
 */
function Folding({ shown, folded, open, toggle, chips, only = () => true }: ReturnType<typeof useFoldedFields<IssueField>> & {
  chips: boolean
  /** Of these fields, all when absent: on a phone the custom ones stand apart. */
  only?: (f: IssueField) => boolean
}) {
  const items = [
    ...shown.filter(only),
    ...(folded.length ? [{ id: 'fold', node: <FoldButton chips={chips} count={folded.length} open={open} onToggle={toggle} /> }] : []),
    ...(open ? folded.filter(only) : []),
  ]
  return items.map(({ id, node }) => <Fragment key={id}>{node}</Fragment>)
}

function FoldButton({ chips, count, open, onToggle }: { chips: boolean; count: number; open: boolean; onToggle: () => void }) {
  return (
    <button type="button" className={chips ? styles.chip : styles.fold} aria-expanded={open} onClick={onToggle} data-testid="empty-fields">
      <span className={styles.chevron} aria-hidden="true"><ChevronRightIcon size={14} /></span>
      {count} empty {count === 1 ? 'field' : 'fields'}
    </button>
  )
}

/** The phone's status and next step, over the title, and why the server refused one. */
export function StatusAbove({ error, ...props }: Shown) {
  const singleKeys = useSingleKeysOn()
  return (
    <div>
      <StatusStep {...props} chips singleKeys={singleKeys} />
      <ErrorNote error={error?.field === 'status' ? error : null} />
    </div>
  )
}

/** The attributes on a phone: a row of chips, with the custom ones below it. */
export function AttributeChips({ error, folds, ...props }: Fields & { statusAbove: boolean }) {
  const { orgId } = useKbContext()
  const singleKeys = useSingleKeysOn()
  const own = issueFields({ ...props, chips: true, singleKeys })
  const custom = customFields({ ...props, orgId })
  const fold = useFoldedFields([...own, ...custom], props.picker, props.canEdit, folds)
  const below = [...fold.shown, ...(fold.open ? fold.folded : [])].filter((f) => custom.includes(f))
  return (
    <>
      <ChipRow wraps={fold.open}>
        <Folding {...fold} chips only={(f) => own.includes(f)} />
      </ChipRow>
      {below.length > 0 && <div className={styles.belowChips}>{below.map(({ id, node }) => <Fragment key={id}>{node}</Fragment>)}</div>}
      <ErrorNote error={props.statusAbove && error?.field === 'status' ? null : error} />
    </>
  )
}

function ErrorNote({ error }: { error: FieldError | null }) {
  if (!error) return null
  return (
    <p className={`${rowNote.note} ${rowNote.error}`} data-testid={`${error.field}-error`}>
      {error.message}
    </p>
  )
}

/** A row that scrolls sideways, or with its empty fields open `wraps`, so all can be reached. It shows a persistent cue only while it actually
 * overflows, including on systems where overlay scrollbars disappear when idle. */
function ChipRow({ wraps, children }: { wraps: boolean; children: ReactNode }) {
  const { row, overflow, left, right } = useScrollEdges(children)
  return (
    <div>
      <div ref={row} className={styles.chips} data-wraps={wraps || undefined} data-focus-ring="self" role="group" aria-label={overflow ? 'Attributes, scroll horizontally for more' : 'Attributes'} tabIndex={overflow ? 0 : undefined}>
        {children}
      </div>
      <p className={styles.scrollCue} data-testid="attr-scroll-cue" aria-hidden="true" data-visible={overflow || undefined}>
        {left ? '← ' : ''}Scroll for more{right ? ' →' : ''}
      </p>
    </div>
  )
}
