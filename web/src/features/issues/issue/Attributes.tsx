import { Fragment } from 'react'
import { useKbContext } from '../../../data/kbContext'
import { useSingleKeysOn } from '../../../data/preferences'
import { BottomSheet } from '../../../ui/BottomSheet'
import type { AttributesProps } from './attributeTrigger'
import { customFields, issueFields } from './issueFields'
import { StatusStep } from './StatusStep'
import type { FieldError } from './useAttributeEdits'
import { useFoldedFields, type Folds } from './useFoldedFields'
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
type Fields = Shown & { folds: Folds; /** The status stands over the title: it is left out here. */ statusAbove?: boolean }

/** The attributes as the side panel's rows, the empty ones folded, with a hint of their keys. */
export function AttributeSidebar({ error, folds, ...props }: Fields) {
  const { orgId } = useKbContext()
  const singleKeys = useSingleKeysOn()
  const { canEdit, picker } = props
  const fields = [...issueFields({ ...props, singleKeys }), ...customFields({ ...props, orgId })]
  const { shown, folded, open, toggle } = useFoldedFields(fields, picker, canEdit, folds)
  // One list with keys: a field that moves in it keeps the focus.
  const items = [
    ...shown,
    ...(folded.length ? [{ id: 'fold', node: <FoldButton count={folded.length} open={open} onToggle={toggle} /> }] : []),
    ...(open ? folded : []),
  ]
  return (
    <div className={styles.attrs}>
      {items.map(({ id, node }) => <Fragment key={id}>{node}</Fragment>)}
      {canEdit && singleKeys && (
        <p className={styles.hint} data-testid="attr-hint" aria-hidden="true">
          <span>Click or press</span> <Kbd>S</Kbd> <Kbd>P</Kbd> <Kbd>A</Kbd> <Kbd>T</Kbd> <Kbd>L</Kbd> <Kbd>D</Kbd> <span>to change</span>
        </p>
      )}
      <ErrorNote error={props.statusAbove && error?.field === 'status' ? null : error} />
    </div>
  )
}

/** The line that folds the empty fields, and opens them. */
function FoldButton({ count, open, onToggle }: { count: number; open: boolean; onToggle: () => void }) {
  return (
    <button type="button" className={styles.fold} aria-expanded={open} onClick={onToggle} data-testid="empty-fields">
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
      <StatusStep {...props} overTitle singleKeys={singleKeys} />
      <ErrorNote error={error?.field === 'status' ? error : null} />
    </div>
  )
}

/** The phone's attributes, which "⋯" and their keys open. They stay open for the next one until closed. */
export function AttributeSheet({ onOpened, onClose, returnFocus, ...props }: Fields & { onOpened: () => void; onClose: () => void; returnFocus: () => void }) {
  return (
    <BottomSheet title="Attributes" titled testId="attribute-sheet" onOpened={onOpened} onClose={onClose} returnFocus={returnFocus}>
      <AttributeSidebar {...props} />
    </BottomSheet>
  )
}

/** Why the server refused an attribute. */
export function ErrorNote({ error }: { error: FieldError | null }) {
  if (!error) return null
  return (
    <p className={`${rowNote.note} ${rowNote.error}`} data-testid={`${error.field}-error`}>
      {error.message}
    </p>
  )
}
