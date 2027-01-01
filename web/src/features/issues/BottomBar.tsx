import { useEffect, useImperativeHandle, useRef, type ComponentProps, type Ref, type RefObject } from 'react'
import { classes } from '../../ui/classes'
import styles from './BottomBar.module.css'

/**
 * Tells the frame how high the bar is: the right column ends above it. While
 * it is pinned it covers the bottom of the content box: focus and scroll targets
 * stop above it, and the message stands on it.
 */
function useCoveredHeight(ref: RefObject<HTMLElement | null>, pinned: boolean) {
  useEffect(() => {
    const el = ref.current
    const frame = el?.closest<HTMLElement>('[data-content-box]')?.parentElement
    if (!el || !frame || typeof ResizeObserver === 'undefined') return
    const watch = new ResizeObserver(() => {
      frame.style.setProperty('--bar-below-height', `${el.offsetHeight}px`)
      if (pinned) frame.style.setProperty('--bottom-bar-height', `${el.offsetHeight}px`)
    })
    watch.observe(el)
    return () => {
      watch.disconnect()
      frame.style.removeProperty('--bar-below-height')
      frame.style.removeProperty('--bottom-bar-height')
    }
  }, [ref, pinned])
}

/**
 * The bar across the bottom of an issue: the comment box, or Accept and Send
 * back. `pinned`: it stays at the bottom of the content box (not while the issue
 * is edited, so it never covers the text being written).
 */
export function BottomBar({ pinned, className, ref, ...rest }: ComponentProps<'div'> & { pinned: boolean }) {
  const root = useRef<HTMLDivElement>(null)
  useCoveredHeight(root, pinned)
  useImperativeHandle(ref as Ref<HTMLDivElement>, () => root.current!)
  return <div ref={root} className={classes(styles.bar, className)} data-pinned={pinned || undefined} {...rest} />
}
