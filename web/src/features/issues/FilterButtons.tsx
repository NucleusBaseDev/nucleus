import { classes } from '../../ui/classes'
import { CollapseAllIcon, ExpandAllIcon, FilterIcon } from '../../ui/icons'
import button from '../../ui/button.module.css'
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

/** Folds every group of the list, or unfolds them once all are folded. */
export function FoldAllButton({ allFolded, onToggleAll, className }: { allFolded: boolean; onToggleAll?: () => void; className?: string }) {
  return (
    <button type="button" className={classes(button.ghostButton, className)} disabled={!onToggleAll} onClick={onToggleAll}>
      {allFolded ? <ExpandAllIcon size={14} /> : <CollapseAllIcon size={14} />}
      {allFolded ? 'Expand all' : 'Collapse all'}
    </button>
  )
}
