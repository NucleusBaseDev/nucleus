import type { Editor } from '@tiptap/core'
import { useLayoutEffect, useRef, useState, type CSSProperties, type RefObject } from 'react'
import { useRelayout } from './useRelayout'

const GAP = 8

type Place = { left: number; top: number; above: boolean; room: number }

/** The part of the box that scrolls (a phone's tab bar is below it) which a soft keyboard leaves free. */
function visibleArea(host: Element) {
  const v = window.visualViewport
  const seen = v ? { top: v.offsetTop, bottom: v.offsetTop + v.height } : { top: 0, bottom: window.innerHeight }
  const scroller = host.closest('[data-content-box]')?.getBoundingClientRect()
  return scroller?.height ? { top: Math.max(seen.top, scroller.top), bottom: Math.min(seen.bottom, scroller.bottom) } : seen
}

/** The box's height without the limit an earlier place gave it. */
function naturalHeight(box: HTMLElement) {
  const room = box.style.getPropertyValue('--room')
  box.style.removeProperty('--room')
  const height = box.offsetHeight
  if (room) box.style.setProperty('--room', room)
  return height
}

/** Where the box goes, measured from the window. */
function placeAt(editor: Editor, host: Element, box: HTMLElement, from: number): Place {
  const c = editor.view.coordsAtPos(Math.min(from, editor.state.doc.content.size))
  const seen = visibleArea(host)
  const height = naturalHeight(box)
  const below = seen.bottom - c.bottom - GAP
  const over = c.top - seen.top - GAP
  // Below the caret, unless it doesn't fit there and there is more room above.
  const above = height > below && over > below
  const room = Math.max(0, above ? over : below)
  const top = above ? c.top - GAP - Math.min(height, room) : c.bottom + GAP
  return { left: c.left, top, above, room }
}

/**
 * Places an open box (`ref`) at a position of the text, inside the host. `--room` is
 * the height it may take. `content` changes when the box's size may. The
 * style is undefined until it is placed, which happens before it is painted.
 */
export function useCaretPlace(o: { editor: Editor; host: RefObject<HTMLElement | null>; open: boolean; from: number; content?: unknown }) {
  const { editor, host, open, from, content } = o
  const box = useRef<HTMLDivElement>(null)
  const [place, setPlace] = useState<Place | null>(null)
  const relayout = useRelayout(host, open)
  useLayoutEffect(() => {
    if (!open || !host.current || !box.current) {
      // Opened again elsewhere, it must not start at its old place: focus and scrolling would go there.
      setPlace(null)
      return
    }
    const inside = host.current.getBoundingClientRect()
    const at = placeAt(editor, host.current, box.current, from)
    const left = Math.max(0, Math.min(at.left - inside.left, inside.width - box.current.offsetWidth))
    setPlace({ ...at, left, top: at.top - inside.top })
  }, [editor, host, open, from, content, relayout])
  const style = open && place ? ({ left: place.left, top: place.top, '--room': `${place.room}px` } as CSSProperties) : undefined
  return { ref: box, style, above: place?.above || undefined }
}
