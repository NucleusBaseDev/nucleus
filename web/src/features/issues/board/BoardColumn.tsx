import type { ReactNode } from 'react'
import type { GroupField, ListGroup } from '../../../data/issueView'
import { FoldColumnIcon, PlusIcon } from '../../../ui/icons'
import { GroupMark } from '../GroupMark'
import { DONE_DAYS } from './useDoneLimit'
import { classes } from '../../../ui/classes'
import { iconButtonLook } from '../../../ui/buttonLook'
import { Button, IconButton } from '../../../ui/Button'
import styles from './BoardColumn.module.css'

/** A column of the board: its head with the fold and + buttons, then `children` while it is open. */
export function BoardColumn({ group, field, count, strip, empty, onToggle, add, phone, over, children }: {
  group: ListGroup
  field: GroupField
  count: string
  /** Shown as a narrow strip: folded by hand, or without issues. */
  strip: boolean
  empty: boolean
  onToggle: () => void
  /** Its +, for who may add an issue there. */
  add?: { name: string; onAdd: () => void }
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
      data-folded={strip ? '' : undefined}
      data-drop={group.value}
      data-over={over ? '' : undefined}
      role={phone ? 'tabpanel' : undefined}
      aria-labelledby={phone ? `column-tab-${id}` : `column-head-${id}`}
      data-testid="board-column"
    >
      <h2 className={styles.columnHead} id={`column-head-${id}`} aria-label={`${group.name} ${count}`}>
        <GroupMark group={group} field={field} />
        <span className={styles.columnName} data-testid="column-name">{group.name}</span>
        <span className={styles.columnCount} data-testid="column-count">{count}</span>
        {field !== 'none' && (
          <button
            type="button"
            className={strip ? styles.strip : classes(iconButtonLook('small'), styles.fold)}
            aria-expanded={!strip}
            aria-label={!strip ? `Fold column, ${group.name}` : empty ? `${group.name}, empty. Open` : `Show ${group.name}, ${summary}`}
            onClick={onToggle}
          >
            {!strip && <FoldColumnIcon />}
          </button>
        )}
        {!strip && add && (
          <IconButton size="small" className={styles.add} aria-label={add.name} onClick={add.onAdd} data-testid="column-add">
            <PlusIcon size={16} />
          </IconButton>
        )}
      </h2>
      {!strip && children}
    </section>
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
