import type { CSSProperties, ReactNode } from 'react'
import type { NestedRow } from '../../data/issueNesting'
import { classes } from '../../ui/classes'
import { ChevronRightIcon } from '../../ui/icons'
import srOnly from '../../ui/srOnly.module.css'
import styles from './RowNesting.module.css'

// What nesting adds to a list row (DESIGN Board & list → List): the indent
// with its guide lines, the arrow of a parent, the count of a closed one, and
// the parent's key.

/**
 * The list item of an issue at its depth. `nesting` is off where no row of the
 * list is nested. A list with sub-issues, nested or not, is `stacked`: on a
 * phone the row's own styles put the title above the rest.
 */
export function NestedItem({ row, className, nesting, stacked, children, ...rest }: {
  row: NestedRow
  className: string
  nesting: boolean
  stacked: boolean
  children: ReactNode
  [data: `data-${string}`]: string | undefined
}) {
  const { depth, goesOn, below, hidden } = row
  return (
    <li
      {...rest}
      className={classes(className, nesting && styles.item)}
      data-stacked={stacked ? '' : undefined}
      style={nesting ? ({ '--depth': depth } as CSSProperties) : undefined}
      aria-level={nesting ? depth + 1 : undefined}
    >
      {goesOn.map((on, k) => {
        const last = k === depth - 1
        if (!last && !on) return null
        // The last level bends to this row; it runs on when more of its rows follow.
        return <span key={k} className={styles.guide} data-elbow={last ? '' : undefined} data-leaf={last && !below ? '' : undefined} data-on={on ? '' : undefined} style={{ '--level': k + 1 } as CSSProperties} aria-hidden="true" />
      })}
      {below > 0 && !hidden && <span className={styles.guide} data-stem="" style={{ '--level': depth + 1 } as CSSProperties} aria-hidden="true" />}
      {children}
    </li>
  )
}

/** The arrow that shows and hides a parent's sub-issues; in a row without any, its empty place. */
export function SubIssuesToggle({ name, closed, onToggle }: { name: string | undefined; closed: boolean; onToggle: () => void }) {
  if (!name) return <span className={styles.toggle} aria-hidden="true" />
  return (
    <button type="button" className={styles.toggle} aria-expanded={!closed} aria-label={`Sub-issues of ${name}`} onClick={onToggle} data-testid="sub-issues-toggle">
      <ChevronRightIcon size={14} />
    </button>
  )
}

/** Done and all of the sub-issues a closed parent hides here. */
export function HiddenCount({ done, all }: { done: number; all: number }) {
  return (
    <span className={styles.count} data-testid="hidden-sub-issues">
      <span aria-hidden="true">{done}/{all}</span>
      <span className={srOnly.srOnly}>{all === 1 ? '1 sub-issue' : `${all} sub-issues`} hidden, {done} done</span>
    </span>
  )
}

/** A sub-issue's parent: said to screen readers where the row is nested under it, shown where it isn't. */
export function ParentHint({ parentKey, nested }: { parentKey: string; nested: boolean }) {
  if (nested) return <span className={srOnly.srOnly}>sub-issue of {parentKey}</span>
  return (
    <span className={styles.parent} data-testid="row-parent">
      <span aria-hidden="true">↳ </span>
      <span className={srOnly.srOnly}>sub-issue of </span>
      {parentKey}
    </span>
  )
}
