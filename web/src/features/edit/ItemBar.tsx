import type { ReactNode, Ref } from 'react'
import styles from './ItemBar.module.css'

/** On the phone, the row over an item's title: what the item is, then its actions. */
export function ItemBar({ children }: { children: ReactNode }) {
  return <div className={styles.itemBar}>{children}</div>
}

/** An item's save state, Edit and version controls: in the frame's top row, or in the phone's item bar. */
export function ItemActions({ ref, children }: { ref?: Ref<HTMLDivElement>; children?: ReactNode }) {
  return (
    <div className={styles.itemActions} data-testid="item-actions" ref={ref}>
      {children}
    </div>
  )
}
