import type { LabelJSON } from '../../data/client'
import { useSession } from '../../data/queries'
import { LabelDot } from '../../ui/LabelDot'
import { paletteOf } from '../../ui/paletteOf'
import { classes } from '../../ui/classes'
import styles from './IssueAtoms.module.css'

// Issue atoms for the assignee and labels (DESIGN Issue atoms; FR-41): shared
// by the attribute sidebar and the list rows. Every atom has a text
// equivalent. The due date is ui/DueText.

/**
 * A person's initial in a 20px circle (DESIGN Issue atoms): the viewer's own
 * in the tile gradient, everyone else's in a palette colour fixed by their
 * user id; no one is a dashed empty circle. Decorative: the name is always
 * written or labelled beside it. Someone whose account is `deactivated` has no
 * colour, and pointing at the circle shows `name`. `className` is for a place
 * with a size of its own.
 */
export function Avatar({ name, userId, deactivated = false, className }: { name: string; userId: string; deactivated?: boolean; className?: string }) {
  const me = useSession().data?.user?.id
  const color = !userId || deactivated ? undefined : userId === me ? 'self' : paletteOf(userId)
  return (
    <span className={classes(styles.avatar, className)} data-color={color} data-empty={userId ? undefined : ''} data-deactivated={deactivated ? '' : undefined} title={deactivated ? name : undefined} aria-hidden="true">
      {userId && name ? [...name][0].toUpperCase() : ''}
    </span>
  )
}

/** A label as a chip: its dot and its name. */
export function LabelChip({ label }: { label: LabelJSON }) {
  return (
    <span className={styles.label} data-testid="label-chip">
      <LabelDot color={label.color} className={styles.dot} />
      {label.name}
    </span>
  )
}
