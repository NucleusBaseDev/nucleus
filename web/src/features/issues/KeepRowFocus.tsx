import { Component, type ReactNode } from 'react'
import { contentBox } from '../../ui/contentBox'

const GROUP = '[data-issue-group]'
type Held = { row: HTMLElement; group: HTMLElement | null }
/** Rows with their place on the screen, the best one to hold first. */
type Seen = { row: HTMLElement; top: number }[]
type Snapshot = { held: Held | null; seen: Seen }

/** The issue's row under `root`, by its link (its first button while it isn't saved). */
function openerIn(root: HTMLElement | null, id: string | undefined) {
  const row = id ? root?.querySelector(`[data-issue-id="${id}"]`) : null
  return row?.querySelector<HTMLElement>('a') ?? row?.querySelector<HTMLElement>('button') ?? null
}

/**
 * Keeps the user on the issue they are on while the list changes.
 *
 * Focus stays on an issue whose row is drawn anew somewhere else in the list:
 * its group changed, or its parent was closed over it, when focus goes to the
 * nearest row still shown above it. (React itself keeps focus on a row that
 * only moves within its group.)
 *
 * And when a group comes or goes, the row with the focus keeps its place on
 * the screen, else the first row in sight, as far as the page can scroll. At
 * the top of the page without a focused row nothing is held: what comes there
 * is to be seen. Browsers hold a place too, but not every one, and not there.
 *
 * A class, because only a class can look at the page right before React
 * changes it.
 */
export class KeepRowFocus extends Component<{
  parentOf: (issueId: string) => string | undefined
  /** The groups shown, in order. */
  groups: string
  children: ReactNode
}> {
  private box: HTMLDivElement | null = null

  getSnapshotBeforeUpdate(before: { groups: string }): Snapshot {
    // An open menu holds focus outside the list, for the row it belongs to.
    const at = document.activeElement?.closest('[role="menu"]') ? this.box?.querySelector('[data-issue-id] [aria-haspopup="menu"][aria-expanded="true"]') : document.activeElement
    const row = at?.closest<HTMLElement>('[data-issue-id]')
    const held = row && this.box?.contains(row) ? { row, group: row.closest<HTMLElement>(GROUP) } : null
    return { held, seen: before.groups === this.props.groups ? [] : this.seen(held?.row) }
  }

  private seen(focused: HTMLElement | undefined): Seen {
    const scroller = contentBox()
    if (!scroller || !this.box) return []
    const edge = scroller.getBoundingClientRect()
    // Below the strip that stays over the rows.
    const from = edge.top + (parseFloat(getComputedStyle(scroller).scrollPaddingTop) || 0)
    const place = (row: HTMLElement) => ({ row, top: row.getBoundingClientRect().top })
    const inSight = ({ top }: { top: number }) => top >= from && top < edge.bottom
    const rows = scroller.scrollTop > 0 ? [...this.box.querySelectorAll<HTMLElement>('[data-issue-id]')].map(place) : []
    return [...(focused ? [place(focused)] : []), ...rows].filter(inSight)
  }

  componentDidUpdate(_props: unknown, _state: unknown, { held, seen }: Snapshot) {
    this.keepFocus(held)
    const kept = seen.find(({ row }) => row.isConnected)
    const moved = kept ? kept.row.getBoundingClientRect().top - kept.top : 0
    if (moved) contentBox()!.scrollTop += moved
  }

  private keepFocus(held: Held | null) {
    if (!held || held.row.isConnected) return
    const { parentOf } = this.props
    const id = held.row.dataset.issueId!
    // Its own group first: an issue with several labels has a row in each.
    const under = (root: HTMLElement | null) => {
      const tried = new Set<string>()
      for (let at = parentOf(id); at && !tried.has(at); at = parentOf(at)) {
        tried.add(at)
        const row = root?.querySelector(`[data-issue-id="${at}"]`)
        if (row?.querySelector('[data-testid="sub-issues-toggle"][aria-expanded="false"]')) return openerIn(root, at)
      }
      return null
    }
    const group = held.group?.isConnected ? held.group : null
    const next = openerIn(group, id) ?? under(group) ?? openerIn(this.box, id) ?? under(this.box)
    next?.focus({ preventScroll: true })
  }

  render() {
    return <div ref={(el) => { this.box = el }}>{this.props.children}</div>
  }
}
