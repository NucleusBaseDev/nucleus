import type { KeyboardEvent, ReactNode } from 'react'
import { ChevronRightIcon } from './icons'
import styles from './GroupHeader.module.css'

/**
 * The header of a group of rows, on Today and in the list (DESIGN, Group
 * header): a press, or ← and →, folds what is below it. `id` names the group
 * for its section.
 */
export function GroupHeader({ id, icon, name, code, count, note, open, onToggle, empty = false, level = 2 }: {
  id?: string
  /** Before the name: the group's status, person or project. */
  icon?: ReactNode
  name: string
  /** A project's key prefix, after the name. */
  code?: string
  count: string | number
  /** At the right, such as "1 overdue". */
  note?: ReactNode
  open: boolean
  onToggle: (open: boolean) => void
  /** Nothing is below it: it steps back. */
  empty?: boolean
  /** The heading's level. */
  level?: 2 | 3
}) {
  const Heading = level === 2 ? 'h2' : 'h3'
  const onKeyDown = (e: KeyboardEvent) => {
    if (e.key !== (open ? 'ArrowLeft' : 'ArrowRight')) return
    e.preventDefault()
    onToggle(!open)
  }
  return (
    <Heading className={styles.groupHead} data-empty={empty ? '' : undefined} data-testid="group-head" id={id}>
      <button type="button" className={styles.toggle} aria-expanded={open} onClick={() => onToggle(!open)} onKeyDown={onKeyDown}>
        <ChevronRightIcon size={14} />
        {icon}
        <span className={styles.name} data-testid="group-name">{name}</span>
        {code && <code className={styles.code} data-testid="group-code">{code}</code>}
        <span className={styles.count}>{count}</span>
        {note && <span className={styles.note}>{note}</span>}
      </button>
    </Heading>
  )
}
