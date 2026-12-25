import type { ProjectRow, IssueRow } from '../../../data/issues'
import type { ParentName } from './family'
import type { Choose } from './useAttributeEdits'
import type { Picker } from './useAttributePicker'
import styles from './Attributes.module.css'

/** What the attributes are read from and changed with. */
export type AttributesProps = {
  issue: IssueRow
  project: ProjectRow
  canEdit: boolean
  picker: Picker | null
  setPicker: (p: Picker | null) => void
  choose: Choose
  /** The parent's key and title, when the issue has one (FR-42). */
  parent?: ParentName
  parentOptions: { value: string; name: string }[]
}

/** `chips`: drawn as the phone's chips, without a label; else as the sidebar's rows. */
export type AttributeFieldProps = AttributesProps & { chips: boolean; singleKeys: boolean }

/** A picker's attribute in words. */
const PICKER_WORD: Record<Picker, string> = { status: 'status', type: 'type', priority: 'priority', assignee: 'assignee', labels: 'labels', due: 'due date', parent: 'parent' }

const capital = (s: string) => s[0].toUpperCase() + s.slice(1)

/** The picker's open state and side, for an attribute's picker. */
export const openState = ({ picker, setPicker, chips }: AttributeFieldProps, which: Picker) => ({
  open: picker === which,
  onOpenChange: (o: boolean) => setPicker(o ? which : null),
  align: chips ? ('start' as const) : ('end' as const),
})

/** The props of the button that opens an attribute's picker. `value` is its value in words, and `key` its shortcut ('' for none). */
export const triggerProps = ({ chips, singleKeys }: AttributeFieldProps, which: Picker, key: string, value: string, extra: Record<string, string | undefined> = {}) => ({
  className: chips ? styles.chip : `${styles.attr} ${styles.button}`,
  'aria-keyshortcuts': singleKeys && key ? key : undefined,
  'aria-label': `${capital(PICKER_WORD[which])}: ${value}, change ${PICKER_WORD[which]}`,
  'data-testid': `issue-${which}`,
  ...extra,
})
