import { useNavigate, useRouterState } from '@tanstack/react-router'
import { useCallback, useEffect, useRef, useState } from 'react'
import { BLOCK_SHOWN, type EditorOutline } from '../../../editor/outline'
import { contentBox } from '../../../ui/contentBox'
import { currentHeading } from './currentHeading'

/** A page with fewer headings has no outline. */
const ENOUGH = 3

/** A heading counts as read a little before it gets to where a link to it lands. */
const AHEAD = 24

export type PageOutlineState = ReturnType<typeof usePageOutline>

/**
 * The page's headings, which of them is being read, and the way to one: it is
 * put in the address as a link to that section, and scrolled to.
 */
export function usePageOutline(orgId: string, pageId: string) {
  const [outline, setOutline] = useState<EditorOutline | null>(null)
  const enough = !!outline && outline.headings.length >= ENOUGH
  // The list over the page, and what had the focus before it.
  const [open, setOpen] = useState(false)
  const opener = useRef<HTMLElement | null>(null)
  const openList = () => {
    opener.current = document.activeElement as HTMLElement | null
    setOpen(true)
  }
  const navigate = useNavigate()
  const inAddress = useRouterState({ select: (s) => (s.location.search as { heading?: string }).heading })
  const { current, left } = useCurrentHeading(outline, inAddress)

  const choose = useCallback(
    (id: string) => {
      // First the address, which keeps the place the page is left at for Back.
      if (id !== inAddress) void navigate({ to: '/o/$orgId/page/$pageId', params: { orgId, pageId }, search: { heading: id } })
      outline?.goTo(id)
    },
    [navigate, orgId, pageId, inAddress, outline],
  )
  return { setOutline, headings: enough ? outline.headings : [], current, left, choose, open, setOpen, openList, opener }
}

/** How far an element is below the top of the box that scrolls it. */
const topIn = (box: HTMLElement, el: Element) => el.getBoundingClientRect().top - box.getBoundingClientRect().top

/**
 * Follows the scrolling. A heading that was gone to stays the current one until
 * the text is scrolled on from there. `left`: it was, since the address is
 * this one, so an editor that starts again doesn't go back to its heading.
 */
function useCurrentHeading(outline: EditorOutline | null, inAddress: string | undefined) {
  const [current, setCurrent] = useState<string>()
  const shown = useRef<{ id: string; top: number } | null>(null)
  const [left, setLeft] = useState(false)
  const [address, setAddress] = useState(inAddress)
  if (address !== inAddress) {
    setAddress(inAddress)
    setLeft(false)
  }
  const ask = useRef(() => {})

  useEffect(() => {
    const box = contentBox()
    if (!box) return
    const onShown = (e: Event) => {
      shown.current = { id: (e as CustomEvent<string>).detail, top: topIn(box, e.target as Element) }
      ask.current()
    }
    box.addEventListener(BLOCK_SHOWN, onShown)
    return () => box.removeEventListener(BLOCK_SHOWN, onShown)
  }, [])

  useEffect(() => {
    const box = contentBox()
    if (!box || !outline) return
    let frame = 0
    const read = () => {
      frame = 0
      // What counts is where it is on the screen: an image that arrives above it changes the scrolling, not that.
      const on = shown.current && outline.elementOf(shown.current.id)
      if (on?.getClientRects().length && Math.abs(topIn(box, on) - shown.current!.top) > 1) {
        shown.current = null
        setLeft(true)
      }
      const top = box.getBoundingClientRect().top + box.clientTop - box.scrollTop
      // Without those in a closed toggle.
      const places = outline.headings.flatMap(({ id }) => {
        const el = outline.elementOf(id)
        return el?.getClientRects().length ? [{ id, top: el.getBoundingClientRect().top - top }] : []
      })
      const target = shown.current?.id
      const line = (parseFloat(getComputedStyle(box).scrollPaddingTop) || 0) + AHEAD
      setCurrent(places.some((p) => p.id === target) ? target : currentHeading(places, { line, scrolled: box.scrollTop, end: box.scrollHeight - box.clientHeight }))
    }
    const later = () => { frame ||= requestAnimationFrame(read) }
    ask.current = later
    later()
    box.addEventListener('scroll', later, { passive: true })
    // Images that arrive, toggles and the window move the headings.
    const sizes = new ResizeObserver(later)
    for (const el of [box, ...box.children]) sizes.observe(el)
    return () => {
      ask.current = () => {}
      cancelAnimationFrame(frame)
      box.removeEventListener('scroll', later)
      sizes.disconnect()
    }
  }, [outline])
  return { current, left }
}
