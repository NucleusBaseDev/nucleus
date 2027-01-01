import type { ReactNode } from 'react'
import type { GroupField, ListGroup } from '../../../data/issueView'
import { FoldColumnIcon } from '../../../ui/icons'
import { GroupMark } from '../GroupMark'
import { DONE_DAYS } from './useDoneLimit'
import { classes } from '../../../ui/classes'
import { iconButtonLook } from '../../../ui/buttonLook'
import { Button } from '../../../ui/Button'
import styles from './BoardColumn.module.css'

/** A column of the board: its head with the fold button, then `children` while it is open. */
export function BoardColumn({ group, field, count, folded, onToggle, phone, over, children }: {
  group: ListGroup
  field: GroupField
  count: string
  folded: boolean
  onToggle: () => void
  phone: boolean
  /** A dragged card is held over it. */
  over: boolean
  children: ReactNode
}) {
  const id = group.value || 'none'
  const summary = `${count} ${count === '1' ? 'issue' : 'issues'}`
  return (
    <section
      id={`column-${id}`}
      className={styles.column}
      data-folded={folded ? '' : undefined}
      data-drop={group.value}
      data-over={over ? '' : undefined}
      role={phone ? 'tabpanel' : undefined}
      aria-labelledby={phone ? `column-tab-${id}` : `column-head-${id}`}
      data-testid="board-column"
    >
      <h2 className={styles.columnHead} id={`column-head-${id}`} aria-label={`${group.name} ${count}`}>
        {!folded && (
          <>
            <GroupMark group={group} field={field} />
            <span className={styles.columnName} data-testid="column-name">{group.name}</span>
            <span className={styles.columnCount} data-testid="column-count">{count}</span>
          </>
        )}
        {field !== 'none' && (
          <button
            type="button"
            className={folded ? styles.strip : classes(iconButtonLook('small'), styles.fold)}
            aria-expanded={!folded}
            aria-label={folded ? `Show ${group.name}, ${summary}` : `Fold column, ${group.name}`}
            title={folded ? `Show ${group.name} · ${summary}` : 'Fold column'}
            onClick={onToggle}
          >
            {folded ? (
              <>
                <GroupMark group={group} field={field} />
                <span className={styles.columnCount} data-testid="column-count">{count}</span>
                <span className={styles.columnName} data-testid="column-name">{group.name}</span>
              </>
            ) : <FoldColumnIcon />}
          </button>
        )}
      </h2>
      {!folded && children}
    </section>
  )
}

/** What a column without cards says. */
export function EmptyColumn({ group }: { group: ListGroup }) {
  const review = group.status?.name.toLowerCase() === 'review'
  return (
    <p className={styles.emptyColumn} data-testid="board-empty">
      {review ? 'Nothing waiting on review' : `Nothing in ${group.name}`}
    </p>
  )
}

/** Under a Done column's cards: the button that shows all of them, or only the recent ones again. */
export function DoneFoot({ count, showAll, onShowAll }: { count: string | number; showAll: boolean; onShowAll: (all: boolean) => void }) {
  return (
    <div className={styles.doneFoot}>
      {!showAll && <small>Done in the last {DONE_DAYS} days</small>}
      <Button kind="quiet" size="small" onClick={() => onShowAll(!showAll)} data-testid="show-all-done">
        {showAll ? `Show the last ${DONE_DAYS} days` : `Show all done · ${count}`}
      </Button>
    </div>
  )
}
