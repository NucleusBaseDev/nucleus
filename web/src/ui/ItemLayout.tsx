import { useLayoutEffect, useRef, useState, type ReactNode } from 'react'
import styles from './ItemLayout.module.css'

/**
 * The text of an issue or page beside its right column (DESIGN Layout & Spacing;
 * FEN-294). The content box scrolls the text. The column stays in place and
 * scrolls on its own when it doesn't fit; where the box is too narrow for both,
 * it goes below the text and there is one scroll.
 */
export function ItemLayout({ side, sideShown, barBelow = false, testId, sideTestId, children }: {
  /** The right column; undefined on a phone that shows it elsewhere. */
  side?: ReactNode
  sideShown: boolean
  /** A bar across the bottom of the box ends the two, such as the comment box. */
  barBelow?: boolean
  testId?: string
  sideTestId?: string
  /** The text. */
  children: ReactNode
}) {
  return (
    <div className={styles.layout} data-testid={testId} data-side-hidden={!sideShown || undefined} data-bar-below={barBelow || undefined}>
      <div className={styles.textColumn}>{children}</div>
      {side !== undefined && (
        <div className={styles.side} data-side-panel="" data-testid={sideTestId} inert={!sideShown}>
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
  const [scrolls, setScrolls] = useState(false)
  useLayoutEffect(() => {
    const el = box.current
    if (!el || !content.current || typeof ResizeObserver === 'undefined') return
    const watch = new ResizeObserver(() => setScrolls(el.scrollHeight > el.clientHeight + 1))
    watch.observe(el)
    watch.observe(content.current)
    return () => watch.disconnect()
  }, [])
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
