import type { IssueRow, ProjectRow } from '../../../data/issues'
import { useIssues } from '../../../data/issuesHooks'
import type { GroupField, ListGroup } from '../../../data/issueView'
import { useKbContext } from '../../../data/kbContext'
import { announce } from '../../../ui/announce'
import type { CardOrder } from '../CardMenu'
import { moveIssue, placeIssue } from '../move'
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

  const move = (issueId: string, from: string, to: string, index = NO_PLACE) => {
    const issue = issues.issue(orgId, issueId)
    const target = groups.find((g) => g.value === to)
    if (!issue || !target) return
    if (from === to) {
      reorder(issue, target, index)
      return
    }
    if (!moveIssue(issues, orgId, issue, project, field, from, target)) return
    if (manual && index !== NO_PLACE) placeIssue(issues, orgId, issue, cardsOf(target), index, true)
    // For the fields shared with list rows, wait for the saved event.
    if (field === 'type') onMoved(issueId)
  }

  /** Moves the card to the place among its column's other cards; how is "up" or "down" from the menu. */
  const reorder = (issue: IssueRow, column: ListGroup, index: number, how?: 'up' | 'down') => {
    const cards = cardsOf(column)
    if (!manual || index === NO_PLACE || cards.findIndex((c) => c.id === issue.id) === index) return
    if (!placeIssue(issues, orgId, issue, cards, index)) return
    announce(`Moved ${issue.key} ${how ? `${how} ` : ''}in ${column.name}. Now position ${index + 1}.`)
    onMoved(issue.id)
  }

  const orderOf = (issue: IssueRow, column: ListGroup, at: number, count: number): CardOrder => ({
    manual,
    up: manual && at > 0 ? () => reorder(issue, column, at - 1, 'up') : undefined,
    down: manual && at < count - 1 ? () => reorder(issue, column, at + 1, 'down') : undefined,
  })

  return { move, orderOf }
}
