import { createPortal } from 'react-dom'
import type { Tip } from './useNameTip'
import styles from './NameTip.module.css'

/** A row's full name beside it. */
export function NameTip({ tip, page, onEnter, onLeave }: { tip: Tip; page: boolean; onEnter: () => void; onLeave: () => void }) {
  return createPortal(
    <div
      className={styles.nameTip}
      data-tree-tooltip={page ? 'page' : 'folder'}
      data-page-id={tip.id}
      role="tooltip"
      style={{ left: tip.left, top: tip.top }}
      onPointerEnter={onEnter}
      onPointerLeave={onLeave}
    >
      {tip.name}
    </div>,
    document.body,
  )
}
