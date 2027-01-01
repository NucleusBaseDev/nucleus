import type { RefObject } from 'react'
import { scrollToTop } from './contentBox'
import { useScrolledAway } from './useScrolledAway'
import styles from './ItemName.module.css'

/**
 * The name of an issue or page in its header, there while its large title is
 * scrolled away (FEN-293); choosing it goes back to the top. It is for the eye
 * and the pointer only, so that a screen reader hears the title once, as the
 * heading; the keyboard has the Home key.
 */
export function ItemName({ name, title }: {
  name: string
  /** The large title. */
  title: RefObject<HTMLElement | null>
}) {
  return useScrolledAway(title, { behindHeader: true }) && name ? <NameButton name={name} title={title} /> : null
}

function NameButton({ name, title }: { name: string; title: RefObject<HTMLElement | null> }) {
  const toTop = () => {
    title.current?.focus({ preventScroll: true })
    scrollToTop()
  }
  return (
    <button type="button" className={styles.name} aria-hidden="true" tabIndex={-1} title={name} data-item-name="" data-testid="item-name" onMouseDown={(e) => e.preventDefault()} onClick={toTop}>
      {name}
    </button>
  )
}
