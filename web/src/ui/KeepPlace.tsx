import { Component, type ReactNode } from 'react'
import { contentBox } from './contentBox'

const PLACE = '[data-keeps-place]'
type Seen = { el: HTMLElement; top: number; focused?: boolean }[]

/**
 * Keeps what the reader looks at where it is on the screen while rows come or
 * go above it, live or from another page: the row with the focus, else the
 * first one in sight, each marked `data-keeps-place`. One that goes up past the
 * others, as a row that changes again does, is followed only with the focus in it. At the top of the screen
 * nothing is held, for what comes there is to be seen, unless the focus is in a
 * row or one is open. Browsers hold a place too, but not every one, and not there.
 *
 * A class, because only a class can look at the page right before React changes
 * it. features/issues/KeepRowFocus.tsx does the same for the rows of a project.
 */
export class KeepPlace extends Component<{
  /** Names what the rows are made of: a change of it may move them. */
  rows: string
  children: ReactNode
}> {
  private box: HTMLDivElement | null = null

  /** What scrolls the rows: the panel they are in, or the screen. */
  private scroller() {
    return this.box?.closest<HTMLElement>('[role="dialog"]') ?? contentBox()
  }

  getSnapshotBeforeUpdate(before: { rows: string }): Seen {
    const scroller = this.scroller()
    if (before.rows === this.props.rows || !scroller || !this.box) return []
    const edge = scroller.getBoundingClientRect()
    // Below the strip that stays over the rows.
    const from = edge.top + (parseFloat(getComputedStyle(scroller).scrollPaddingTop) || 0)
    const at = document.activeElement?.closest<HTMLElement>(PLACE)
    const focused = at && this.box.contains(at) ? [at] : []
    const reading = scroller.scrollTop > 0 || focused.length > 0 || !!this.box.querySelector('[aria-expanded="true"]')
    const rows = reading ? [...focused, ...this.box.querySelectorAll<HTMLElement>(PLACE)] : []
    return rows.map((el, i) => ({ el, top: el.getBoundingClientRect().top, focused: i < focused.length })).filter(({ top }) => top >= from && top < edge.bottom)
  }

  componentDidUpdate(_props: unknown, _state: unknown, seen: Seen) {
    const rows = seen.filter(({ el }) => el.isConnected).map(({ el, top, focused }) => ({ focused, moved: el.getBoundingClientRect().top - top }))
    const wentUp = (moved: number) => moved < 0 && rows.some((r) => r.moved > moved)
    const moved = rows.find((r) => r.focused || !wentUp(r.moved))?.moved ?? 0
    const scroller = this.scroller()
    if (moved && scroller) scroller.scrollTop += moved
  }

  render() {
    return <div ref={(el) => { this.box = el }}>{this.props.children}</div>
  }
}
