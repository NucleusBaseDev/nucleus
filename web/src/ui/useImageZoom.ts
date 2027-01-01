import { useEffect, useRef, useState, type MouseEvent, type PointerEvent, type WheelEvent } from 'react'
import { clampView, filling, fitScale, fitted, follow, onImage, pan, zoomAbout, type Point, type Size, type View } from './imageZoom'

/** A press that moves less than this is a click. */
const CLICK_SLACK = 5
/** Pixels in a line, for a wheel that reports lines. */
const LINE = 16
/** What one arrow key moves. */
const STEP = 80

const ARROWS: Record<string, Point> = {
  ArrowLeft: { x: STEP, y: 0 },
  ArrowRight: { x: -STEP, y: 0 },
  ArrowUp: { x: 0, y: STEP },
  ArrowDown: { x: 0, y: -STEP },
}

/** A place on the stage, from its middle. */
function place(e: MouseEvent<HTMLElement>): Point {
  const box = e.currentTarget.getBoundingClientRect()
  return { x: e.clientX - box.left - box.width / 2, y: e.clientY - box.top - box.height / 2 }
}

function useSizeOf(el: HTMLElement | null): Size {
  const [size, setSize] = useState<Size>({ width: 0, height: 0 })
  useEffect(() => {
    if (!el) return
    const watch = new ResizeObserver(() => setSize({ width: el.clientWidth, height: el.clientHeight }))
    watch.observe(el)
    return () => watch.disconnect()
  }, [el])
  return size
}

/**
 * Zooming and moving one image on a stage, by pointer, wheel and arrow keys.
 * `image` is its size in its own pixels, null until it has loaded, or only its
 * shape when it is `scalable`; a click beside the image calls `onOutside`.
 */
export function useImageZoom(image: Size | null, scalable: boolean, onOutside: () => void) {
  const [stage, setStage] = useState<HTMLElement | null>(null)
  const size = useSizeOf(stage)
  // Null while the image is fitted, so that it stays fitted when the window changes.
  const [moved, setMoved] = useState<View | null>(null)
  // Several pointer events can come before the next render.
  const latest = useRef<View | null>(null)
  const fingers = useRef(new Map<number, Point>())
  const start = useRef<{ view: View; at: Point[] } | null>(null)
  const dragged = useRef(false)

  const own = image && size.width > 0 && size.height > 0 ? { image, stage: size } : null
  const frame = own && scalable ? { image: filling(own), stage: size } : own
  const now = (view: View | null) => frame && (view ? clampView(view, frame) : fitted(frame))
  /** Null for a view that shows no more than the fitted one, as after the window has grown. */
  const zoomedIn = (view: View | null) => (view && frame && view.scale > fitScale(frame) * 1.001 ? view : null)
  const show = (view: View | null) => {
    latest.current = zoomedIn(view)
    setMoved(latest.current)
  }
  const larger = !!frame && fitScale(frame) < 1

  const toggle = (at: Point = { x: 0, y: 0 }) => {
    if (zoomedIn(latest.current) || !frame) show(null)
    else if (larger) show(zoomAbout(fitted(frame), 1, at, frame))
  }

  /** Each finger that comes or goes starts a new gesture from here. */
  const restart = () => {
    const view = now(latest.current)
    const at = [...fingers.current.values()].slice(0, 2)
    start.current = view && at.length ? { view, at } : null
  }

  const onPointerDown = (e: PointerEvent<HTMLElement>) => {
    if (e.button !== 0) return
    // A drag goes on outside the window and over the buttons.
    e.currentTarget.setPointerCapture(e.pointerId)
    dragged.current = fingers.current.size > 0
    fingers.current.set(e.pointerId, place(e))
    restart()
  }
  const onPointerMove = (e: PointerEvent<HTMLElement>) => {
    if (!fingers.current.has(e.pointerId) || !start.current || !frame) return
    fingers.current.set(e.pointerId, place(e))
    const { view, at } = start.current
    const to = [...fingers.current.values()].slice(0, 2)
    dragged.current ||= Math.hypot(to[0].x - at[0].x, to[0].y - at[0].y) > CLICK_SLACK
    if (dragged.current) show(follow(view, at, to, frame))
  }
  const onPointerEnd = (e: PointerEvent<HTMLElement>) => {
    if (fingers.current.delete(e.pointerId)) restart()
  }
  const onClick = (e: MouseEvent<HTMLElement>) => {
    if (dragged.current) return
    const at = place(e)
    const view = now(latest.current)
    if (view && frame && onImage(at, view, frame)) toggle(at)
    else onOutside()
  }
  const move = (by: Point) => {
    const view = zoomedIn(latest.current)
    if (view && frame) show(pan(view, by, frame))
  }
  const onWheel = (e: WheelEvent) => {
    // With Ctrl the browser zooms its page.
    if (e.ctrlKey) return
    const unit = e.deltaMode === 1 ? LINE : 1
    move({ x: -e.deltaX * unit, y: -e.deltaY * unit })
  }
  /** Moves the zoomed image for an arrow key; false for any other key. */
  const moveByKey = (key: string) => {
    if (!zoomedIn(latest.current) || !Object.hasOwn(ARROWS, key)) return false
    move(ARROWS[key])
    return true
  }

  return {
    /** The size `view` scales. */
    drawn: frame?.image,
    view: now(moved),
    zoomed: !!zoomedIn(moved),
    larger,
    toggle: () => toggle(),
    moveByKey,
    stage: { ref: setStage, onPointerDown, onPointerMove, onPointerUp: onPointerEnd, onPointerCancel: onPointerEnd, onClick, onWheel },
  }
}
