import { useEffect, type RefObject } from 'react'

/** An element the top edge of the box was in or above: `gap` below the edge, or with this share of it above. */
type Mark = { el: Element; gap: number; share: number }

/** How long the layout may take to settle once the window has its new width: what is measured is drawn again. */
const SETTLES_MS = 1000

/** Where the text starts that isn't under the strip. */
const edgeOf = (box: HTMLElement) => box.getBoundingClientRect().top + (parseFloat(getComputedStyle(box).scrollPaddingTop) || 0)

/** What is at the top of the box, from the screen down to one line or block: the smallest that is still there afterwards is followed. */
function marksAt(box: HTMLElement): Mark[] {
  const edge = edgeOf(box)
  const marks: Mark[] = []
  let children: Element[] = [...box.children].filter((el) => !el.matches('[data-top-bar]'))
  while (children.length) {
    const next = children.find((el) => {
      const r = el.getBoundingClientRect()
      return r.height > 0 && r.bottom > edge
    })
    if (!next) break
    const r = next.getBoundingClientRect()
    marks.unshift({ el: next, gap: Math.max(0, r.top - edge), share: Math.max(0, edge - r.top) / r.height })
    if (r.top >= edge) break
    children = [...next.children]
  }
  return marks
}

/** What holds the caret: the block of an editor, or a field. */
function caretIn(box: HTMLElement) {
  const field = document.activeElement
  if (!(field instanceof HTMLElement) || !box.contains(field) || !field.matches('input, textarea, [contenteditable="true"]')) return null
  const at = field.isContentEditable ? window.getSelection()?.anchorNode : field
  return at instanceof Element ? at : at?.parentElement ?? null
}

function inView(box: HTMLElement, el: Element) {
  const r = el.getBoundingClientRect()
  return r.bottom > edgeOf(box) && r.top < box.getBoundingClientRect().bottom
}

/**
 * Keeps the text that is at the top of the box there when the window gets wider
 * or narrower: turned, or resized across the widths where the layout changes.
 * The browser's own anchoring gives up when the box itself changes, and then
 * other text stands at the same distance. The place is taken whenever the box
 * has scrolled, for afterwards it is too late; a box at its top stays there.
 */
export function useHoldPlace(ref: RefObject<HTMLElement | null>) {
  useEffect(() => {
    const box = ref.current
    if (!box || typeof ResizeObserver === 'undefined') return
    let width = window.innerWidth
    let marks: Mark[] = []
    // Scrolled away from while writing, the caret stays out of view.
    let caretLeft = false
    let frame = 0
    let timer: ReturnType<typeof setTimeout> | undefined
    const look = () => {
      frame = 0
      marks = box.scrollTop > 0 ? marksAt(box) : []
      const caret = caretIn(box)
      caretLeft = !!caret && !inView(box, caret)
    }
    const onScroll = () => {
      if (timer === undefined) frame ||= requestAnimationFrame(look)
    }
    const hold = () => {
      if (timer === undefined) return
      const mark = marks.find(({ el }) => el.isConnected && el.getClientRects().length)
      if (mark) {
        const r = mark.el.getBoundingClientRect()
        box.scrollTop += r.top + mark.share * r.height - mark.gap - edgeOf(box)
      }
      // Text that wraps differently can move the caret out of view.
      const caret = caretLeft ? null : caretIn(box)
      if (caret && !inView(box, caret)) caret.scrollIntoView({ block: 'nearest' })
    }
    const stop = () => {
      clearTimeout(timer)
      timer = undefined
    }
    const onResize = () => {
      if (window.innerWidth === width) return
      // A scroll that was not looked at yet: too late to measure it, for the width has changed.
      cancelAnimationFrame(frame)
      frame = 0
      width = window.innerWidth
      clearTimeout(timer)
      timer = setTimeout(stop, SETTLES_MS)
    }
    const sizes = new ResizeObserver(hold)
    const watch = () => {
      sizes.disconnect()
      for (const el of [box, ...box.children]) sizes.observe(el)
    }
    watch()
    // Another screen has other elements.
    const screens = new MutationObserver(watch)
    screens.observe(box, { childList: true })
    const inputs = ['wheel', 'touchstart', 'pointerdown', 'keydown'] as const
    box.addEventListener('scroll', onScroll, { passive: true })
    window.addEventListener('resize', onResize)
    for (const type of inputs) window.addEventListener(type, stop, { capture: true, passive: true })
    return () => {
      stop()
      cancelAnimationFrame(frame)
      sizes.disconnect()
      screens.disconnect()
      box.removeEventListener('scroll', onScroll)
      window.removeEventListener('resize', onResize)
      for (const type of inputs) window.removeEventListener(type, stop, { capture: true })
    }
  }, [ref])
}
