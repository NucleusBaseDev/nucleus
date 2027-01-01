import type { SiblingPlace } from '../../../data/issueNesting'
import type { IssueRow } from '../../../data/issues'
import { useIssues } from '../../../data/issuesHooks'
import type { ListGroup } from '../../../data/issueView'
import { useKbContext } from '../../../data/kbContext'
import { menuOrder, reorderIssue } from '../move'
import type { MenuOrder } from '../OrderMenu'
import { movedWithin } from '../undoOffer'
import { useOfferUndo } from '../../undo'

/**
 * Gives a row's menu its Move up and Move down among its siblings. Only the
 * row's own place is written: its sub-issues are listed under it wherever it
 * goes. `onMoved` clears an earlier refusal.
 */
export function useRowMoves({ manual, onMoved }: { manual: boolean; onMoved: (issueId: string) => void }) {
  const { orgId } = useKbContext()
  const issues = useIssues()
  const offerUndo = useOfferUndo()
  return (issue: IssueRow, { among, at, under }: SiblingPlace, group: ListGroup): MenuOrder =>
    menuOrder(manual, at, among.length, (index, how) => {
      const where = under ? `under ${under.key ?? under.title}` : `in ${group.name}`
      let moved = false
      offerUndo(() => {
        moved = reorderIssue(issues, orgId, issue, among, index)
      }, movedWithin(issue, where, index, how))
      if (moved) onMoved(issue.id)
    })
}
