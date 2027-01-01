import type { KeyboardEvent, RefObject } from 'react'
import type { GroupField, ListGroup } from '../../../data/issueView'
import { GroupMark } from '../GroupMark'
import styles from './BoardTabs.module.css'

/** The phone's column tabs. A dragged card drops on them too: `over` is the column it is held over. */
export function BoardTabs({ ref, groups, field, active, over, countOf, onKey, onChoose }: {
  ref: RefObject<HTMLDivElement | null>
  groups: ListGroup[]
  field: GroupField
  active: number
  over: string | undefined
  countOf: (g: ListGroup) => string
  onKey: (e: KeyboardEvent<HTMLElement>, i: number) => void
  onChoose: (i: number) => void
}) {
  return (
    <div className={styles.tabs} ref={ref} role="tablist" aria-label="Columns">
      {groups.map((g, i) => (
        <button
          key={g.value || 'none'}
          type="button"
          role="tab"
          id={`column-tab-${g.value || 'none'}`}
          className={styles.tab}
          aria-selected={i === active}
          aria-controls={`column-${g.value || 'none'}`}
          tabIndex={i === active ? 0 : -1}
          onKeyDown={(e) => onKey(e, i)}
          data-drop={g.value}
          data-over={over === g.value ? '' : undefined}
          onClick={() => onChoose(i)}
          data-testid="board-tab"
        >
          <GroupMark group={g} field={field} />
          <span>{g.name}</span>
          <span className={styles.count}>{countOf(g)}</span>
        </button>
      ))}
    </div>
  )
}

/** Which column is in view, as dots under the board. */
export function BoardDots({ groups, active }: { groups: ListGroup[]; active: number }) {
  return (
    <div className={styles.dots} aria-hidden="true">
      {groups.map((g, i) => (
        <i key={g.value || 'none'} data-on={i === active ? '' : undefined} />
      ))}
    </div>
  )
}
