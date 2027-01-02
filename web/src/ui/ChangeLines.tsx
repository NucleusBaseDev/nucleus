import type { ReactNode } from 'react'
import { classes } from './classes'
import styles from './ChangeLines.module.css'

/** One change of a run: what was done, in full, then its time and what can be done with it. */
export type ChangeLine = { key: string; words: string; end: ReactNode }

/**
 * The changes behind a line that stands for several, oldest first (DESIGN,
 * Timeline and Activity; FEN-327). `id` is for the aria-controls of the button
 * that opens them. Each line is a place to hold while others arrive (KeepPlace).
 */
export function ChangeLines({ id, lines, className }: { id: string; lines: ChangeLine[]; className?: string }) {
  return (
    <ul className={classes(styles.lines, className)} id={id} data-testid="change-lines">
      {lines.map((l) => (
        <li key={l.key} className={styles.line} data-keeps-place="">
          <span className={styles.words}>{l.words}</span>
          {l.end}
        </li>
      ))}
    </ul>
  )
}
