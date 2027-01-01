/** The arithmetic of the image viewer. Points are measured from the middle of the stage, the area the image may fill. */

export type Point = { x: number; y: number }
export type Size = { width: number; height: number }
/** The image in its own pixels, and the stage. */
export type Frame = { image: Size; stage: Size }
/** How large the image is drawn (1 is its real size), and where its middle is. */
export type View = Point & { scale: number }

/** Past this a pinch shows only blurred pixels. */
const MAX_SCALE = 4

const between = (value: number, low: number, high: number) => Math.min(Math.max(value, low), high)

/** The scale that shows the whole image. A small one keeps its real size. */
export const fitScale = ({ image, stage }: Frame) => Math.min(1, stage.width / image.width, stage.height / image.height)

/** A drawing without a size of its own has no real size: it is as large as the stage allows. */
export function filling({ image, stage }: Frame): Size {
  const by = Math.min(stage.width / image.width, stage.height / image.height)
  return { width: image.width * by, height: image.height * by }
}

export const fitted = (frame: Frame): View => ({ scale: fitScale(frame), x: 0, y: 0 })

/** The nearest view that leaves no gap beside an image larger than the stage, and keeps a smaller one in the middle. */
export function clampView({ scale, x, y }: View, frame: Frame): View {
  const s = between(scale, fitScale(frame), MAX_SCALE)
  const reach = (image: number, stage: number) => Math.max(0, (image * s - stage) / 2)
  const [across, down] = [reach(frame.image.width, frame.stage.width), reach(frame.image.height, frame.stage.height)]
  return { scale: s, x: between(x, -across, across), y: between(y, -down, down) }
}

/** The view at `scale` in which what was at `from` is at `to`, as far as the edges allow. */
function carry(view: View, scale: number, from: Point, to: Point, frame: Frame): View {
  const s = between(scale, fitScale(frame), MAX_SCALE)
  const by = s / view.scale
  return clampView({ scale: s, x: to.x - (from.x - view.x) * by, y: to.y - (from.y - view.y) * by }, frame)
}

/** Zooms with the point `at` staying where it is. */
export const zoomAbout = (view: View, scale: number, at: Point, frame: Frame) => carry(view, scale, at, at, frame)

export const pan = (view: View, by: Point, frame: Frame) => clampView({ ...view, x: view.x + by.x, y: view.y + by.y }, frame)

const middle = ([a, b]: Point[]): Point => ({ x: (a.x + b.x) / 2, y: (a.y + b.y) / 2 })
const apart = ([a, b]: Point[]) => Math.max(1, Math.hypot(a.x - b.x, a.y - b.y))

/** Follows the fingers from where they were at `view`: one moves the image, two also zoom it. */
export function follow(view: View, from: Point[], to: Point[], frame: Frame): View {
  if (from.length < 2) return pan(view, { x: to[0].x - from[0].x, y: to[0].y - from[0].y }, frame)
  return carry(view, (view.scale * apart(to)) / apart(from), middle(from), middle(to), frame)
}

/** Whether the point is on the image. */
export const onImage = (at: Point, view: View, { image }: Frame) =>
  Math.abs(at.x - view.x) <= (image.width * view.scale) / 2 && Math.abs(at.y - view.y) <= (image.height * view.scale) / 2
