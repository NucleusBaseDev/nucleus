import type { IssueRow, ProjectRow } from '../../../data/issues'
import { useIssues } from '../../../data/issuesHooks'
import type { GroupField, ListGroup } from '../../../data/issueView'
import { useKbContext } from '../../../data/kbContext'
import { menuOrder, moveIssue, placeIssue, reorderIssue } from '../move'
import type { MenuOrder } from '../OrderMenu'
import { movedTo, movedWithin } from '../undoOffer'
import { useOfferUndo } from '../../undo'
import { NO_PLACE } from './dropPlace'

/**
 * Moves cards: `move` to another column, or to a place in one; `orderOf` gives
 * the card's menu its Move up and Move down. `onMoved` clears earlier refusals on type changes and reorders.
 */
export function useCardMoves({ project, groups, field, manual, cardsOf, onMoved }: {
  project: ProjectRow
  groups: ListGroup[]
  field: GroupField
  manual: boolean
  cardsOf: (group: ListGroup) => IssueRow[]
  onMoved: (issueId: string) => void
}) {
  const { orgId } = useKbContext()
  const issues = useIssues()
  const offerUndo = useOfferUndo()

  const move = (issueId: string, from: string, to: string, index = NO_PLACE) => {
    const issue = issues.issue(orgId, issueId)
    const target = groups.find((g) => g.value === to)
    if (!issue || !target) return
    if (from === to) {
      reorder(issue, target, index)
      return
    }
    // No one can be assigned to someone who left.
    if (target.left) return
    let moved = false
    offerUndo(() => {
      moved = moveIssue(issues, orgId, issue, project, field, from, target)
      if (moved && manual && index !== NO_PLACE) placeIssue(issues, orgId, issue, cardsOf(target), index, true)
    }, movedTo(issue, target.name))
    if (!moved) return
    // For the fields shared with list rows, wait for the saved event.
    if (field === 'type') onMoved(issueId)
  }

  /** Moves the card to the place among its column's other cards; how is "up" or "down" from the menu. */
  const reorder = (issue: IssueRow, column: ListGroup, index: number, how?: 'up' | 'down') => {
    if (!manual || index === NO_PLACE) return
    let moved = false
    offerUndo(() => {
      moved = reorderIssue(issues, orgId, issue, cardsOf(column), index)
    }, movedWithin(issue, `in ${column.name}`, index, how))
    if (moved) onMoved(issue.id)
  }

  const orderOf = (issue: IssueRow, column: ListGroup, at: number, count: number): MenuOrder =>
    menuOrder(manual, at, count, (index, how) => reorder(issue, column, index, how))

  return { move, orderOf }
}
