import type { ReactNode, Ref } from 'react'
import styles from './ItemBar.module.css'

/** The phone's one line over an item, kept at the top while it scrolls: where it is, its actions, the side panel toggle. */
export function ItemBar({ children }: { children: ReactNode }) {
  return (
    <div className={styles.itemBar} data-testid="item-bar">
      {children}
    </div>
  )
}

/** An item's save state and controls: in the frame's top row, or in the phone's item bar. */
export function ItemActions({ ref, children }: { ref?: Ref<HTMLDivElement>; children?: ReactNode }) {
  return (
    <div className={styles.itemActions} data-testid="item-actions" ref={ref}>
      {children}
    </div>
  )
}
