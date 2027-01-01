/** Where a heading is: its top from the top of the text, in px. */
export type HeadingPlace = { id: string; top: number }

/** How far before the end the headings that can't get to the line take turns, each. */
const TURN = 60

/**
 * The heading being read: the last one above the line, or the first before any
 * is. The last headings of a page may be too near its end to get there; they
 * take turns over the last of the scrolling, so at the very end it is the last
 * one. It depends on the place only, so it is the same scrolling up and down.
 * `line` is how far below the top of the box a heading counts as read, `end`
 * the farthest the box scrolls.
 */
export function currentHeading(places: HeadingPlace[], { line, scrolled, end }: { line: number; scrolled: number; end: number }): string | undefined {
  // Where the box has to be scrolled to for each.
  const reached = places.map((p) => p.top - line)
  const late = reached.findIndex((at) => at > end)
  if (late >= 0) {
    const count = places.length - late
    const from = Math.max(0, reached[late - 1] ?? 0, end - TURN * count)
    for (let n = 0; n < count; n++) reached[late + n] = from + ((end - from) * (n + 1)) / count
  }
  let current = places[0]?.id
  // A page that fits doesn't scroll: it is read from its first heading. A box stops up to a pixel short of its end.
  if (end > 1) for (const [n, at] of reached.entries()) if (at <= scrolled + 1) current = places[n].id
  return current
}
