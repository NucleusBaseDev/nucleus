import { useSession } from '../data/queries'
import { paletteOf } from './paletteOf'
import { classes } from './classes'
import styles from './Avatar.module.css'

/**
 * A person's initial in a circle (DESIGN Issue atoms), 20px unless its place sets --avatar-size: the viewer's own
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
