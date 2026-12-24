import { createPortal } from 'react-dom'
import type { Tip } from './useNameTip'

/** A row's full name beside it. A page's keeps its own class. */
export function NameTip({ tip, page, onEnter, onLeave }: { tip: Tip; page: boolean; onEnter: () => void; onLeave: () => void }) {
  return createPortal(
    <div
      className={`tree-tooltip${page ? ' tree-page-tooltip' : ''}`}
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
