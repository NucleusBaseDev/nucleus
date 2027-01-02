import { FilterIcon } from '../../ui/icons'
import styles from './FilterButtons.module.css'

/** What the Filter button shows: its icon, its name and how many filters are on. */
export function FilterLabel({ count }: { count: number }) {
  return (
    <>
      <FilterIcon size={14} />
      Filter
      {count > 0 && <span className={styles.activeCount} aria-hidden="true">{count}</span>}
    </>
  )
}
