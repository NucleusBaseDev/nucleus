import type { LabelColor } from '../data/client'
import { classes } from './classes'
import { LABEL_COLOR_NAME } from './labelColors'
import styles from './LabelDot.module.css'

/** A label's colour as a dot. `named` gives it the colour's name, for a place where no label name is written beside it. `className` is for a place with a size of its own. */
export function LabelDot({ color, named = false, className }: { color: LabelColor; named?: boolean; className?: string }) {
  return named ? (
    <span className={classes(styles.dot, className)} data-color={color} role="img" aria-label={LABEL_COLOR_NAME[color]} />
  ) : (
    <span className={classes(styles.dot, className)} data-color={color} aria-hidden="true" />
  )
}
