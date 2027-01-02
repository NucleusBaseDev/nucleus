import { useRef, type ReactNode } from 'react'
import { PanelToggle } from './PanelToggle'
import { useModalPanel } from './useModalPanel'
import { useScrolls } from './useScrolls'
import styles from './ItemLayout.module.css'

/**
 * The text of an issue or page beside its right column (DESIGN Layout & Spacing;
 * FEN-294). The content box scrolls the text. The column stays in place and
 * scrolls on its own when it doesn't fit; where the box is too narrow for both,
 * it goes below the text and there is one scroll. On a tablet it opens over the
 * text instead, modal while it is open.
 */
export function ItemLayout({ side, sideShown, over, barBelow = false, testId, sideTestId, children }: {
  /** The right column; undefined on a phone that shows it elsewhere. */
  side?: ReactNode
  sideShown: boolean
  /** The column opens over the text, and how to close it; undefined where it stands beside or below the text. */
  over?: { onClose: () => void }
  /** A bar across the bottom of the box ends the two, such as the comment box. */
  barBelow?: boolean
  testId?: string
  sideTestId?: string
  /** The text. */
  children: ReactNode
}) {
  const column = useRef<HTMLDivElement>(null)
  const open = !!over && sideShown && !!side
  const close = useModalPanel(column, { open, onClose: () => over?.onClose(), toggle: () => document.querySelector('[data-testid="side-panel-toggle"]') })
  return (
    <div className={styles.layout} data-testid={testId} data-side-hidden={!sideShown || undefined} data-over={!!over || undefined} data-bar-below={barBelow || undefined}>
      <div className={styles.textColumn}>{children}</div>
      {side !== undefined && (
        <div ref={column} className={styles.side} data-side-panel="" data-testid={sideTestId} inert={!sideShown} {...(open ? { role: 'dialog', 'aria-modal': true, 'aria-label': 'Side panel' } : {})}>
          {/* In the place of the strip's own, which is out of reach meanwhile. */}
          {open && <div className={styles.close}><PanelToggle side="right" shown within onToggle={close} /></div>}
          <SideScroll>{side}</SideScroll>
        </div>
      )}
    </div>
  )
}

/** It takes the focus only while it scrolls, so the keys that scroll work in it. */
function SideScroll({ children }: { children: ReactNode }) {
  const box = useRef<HTMLDivElement>(null)
  const content = useRef<HTMLDivElement>(null)
  const scrolls = useScrolls(box, content)
  return (
    <div
      ref={box}
      className={styles.scroll}
      data-testid="side-scroll"
      data-scrolls={scrolls || undefined}
      data-focus-ring="self inset"
      {...(scrolls ? { tabIndex: 0, role: 'group', 'aria-label': 'Right column' } : {})}
    >
      <div ref={content}>{children}</div>
    </div>
  )
}
