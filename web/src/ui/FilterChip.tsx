import { CloseIcon } from './icons'
import styles from './FilterChip.module.css'

/** A filter that is on, as an accent pill with × (DESIGN, Pill). Pressing it takes the filter off. */
export function FilterChip({ label, name, onRemove, 'data-testid': testId }: {
  /** What the button does, in full: "Remove filter: Item type, Issues". */
  label: string
  /** What the pill says: "Issues". A long name is shortened. */
  name: string
  onRemove: () => void
  'data-testid'?: string
}) {
  return (
    <button type="button" className={styles.chip} aria-label={label} onClick={onRemove} data-testid={testId}>
      <span className={styles.pill}>
        <span className={styles.name}>{name}</span>
        <CloseIcon size={12} />
      </span>
    </button>
  )
}
