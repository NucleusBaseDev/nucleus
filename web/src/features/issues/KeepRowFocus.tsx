import { Component, type ReactNode } from 'react'

const GROUP = '[data-issue-group]'
type Held = { row: HTMLElement; group: HTMLElement | null }

/** The issue's row under `root`, by its link (its first button while it isn't saved). */
function openerIn(root: HTMLElement | null, id: string | undefined) {
  const row = id ? root?.querySelector(`[data-issue-id="${id}"]`) : null
  return row?.querySelector<HTMLElement>('a') ?? row?.querySelector<HTMLElement>('button') ?? null
}

/**
 * Keeps focus on an issue whose row is drawn anew somewhere else in the list:
 * its group changed, or its parent was closed over it, when focus goes to the
 * nearest row still shown above it. (React itself keeps focus on a row that
 * only moves within its group.) A class, because only a class can look at the
 * page right before React changes it.
 */
export class KeepRowFocus extends Component<{ parentOf: (issueId: string) => string | undefined; children: ReactNode }> {
  private box: HTMLDivElement | null = null

  getSnapshotBeforeUpdate(): Held | null {
    // An open menu holds focus outside the list, for the row it belongs to.
    const at = document.activeElement?.closest('[role="menu"]') ? this.box?.querySelector('[data-issue-id] [aria-haspopup="menu"][aria-expanded="true"]') : document.activeElement
    const row = at?.closest<HTMLElement>('[data-issue-id]')
    return row && this.box?.contains(row) ? { row, group: row.closest<HTMLElement>(GROUP) } : null
  }

  componentDidUpdate(_props: unknown, _state: unknown, held: Held | null) {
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
