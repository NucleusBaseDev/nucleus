import { Button } from '../../ui/Button'
import { CollapseAllIcon, ExpandAllIcon, FilterIcon } from '../../ui/icons'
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
    <Button className={className} unavailable={onToggleAll ? undefined : 'There are no groups to fold.'} onClick={onToggleAll}>
      {allFolded ? <ExpandAllIcon size={14} /> : <CollapseAllIcon size={14} />}
      {allFolded ? 'Expand all' : 'Collapse all'}
    </Button>
  )
}
