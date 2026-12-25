import type { Priority } from '../../data/client'
import type { IssueRow, IssuesData, ProjectRow } from '../../data/issues'
import type { GroupField, ListGroup } from '../../data/issueView'
import { announce } from '../../ui/announce'
import type { MenuOrder } from './OrderMenu'
import { changeStatus } from './status'

/**
 * Moving a card from one board column to another writes the grouped
 * attribute (FR-46, FR-47): status, type, priority or assignee ('' is
 * Unassigned). Grouped by label, the card's label `from` is replaced by `to`
 * and its other labels stay; No label ('') removes `from`, and from No label
 * `to` is added (owner, 2026-12-11). The change is optimistic; a refusal
 * snaps it back (data layer). Returns false when there is nothing to write.
 */
export function moveIssue(issues: IssuesData, orgId: string, issue: IssueRow, project: ProjectRow, field: GroupField, from: string, to: ListGroup): boolean {
  if (from === to.value) return false
  const key = issue.key ?? issue.title
  switch (field) {
    case 'status': {
      if (!to.status || issue.statusId === to.status.id) return false
      changeStatus(issues, orgId, issue, project, to.status)
      break
    }
    case 'type':
      if (issue.typeId === to.value) return false
      issues.setType(orgId, issue.id, to.value)
      break
    case 'priority':
      if (issue.priority === to.value) return false
      issues.setPriority(orgId, issue.id, to.value as Priority)
      break
    case 'assignee':
      if ((issue.assigneeId ?? '') === to.value) return false
      issues.setAssignee(orgId, issue.id, to.value)
      break
    case 'label': {
      const has = issue.labelIds ?? []
      const add = to.value && !has.includes(to.value) ? [to.value] : []
      const remove = from && has.includes(from) ? [from] : []
      if (!add.length && !remove.length) return false
      issues.changeLabels(orgId, issue.id, add, remove)
      break
    }
    default:
      return false
  }
  announce(`Moved ${key} to ${to.name}`)
  return true
}

/**
 * Puts the issue at `index` among `cards`, the ones shown around it, in the
 * project's order by hand (AD-12). Only cards the server knows can say the
 * place; new ones not saved yet go on top anyway. Returns false when that
 * leaves nothing to write. `afterMove` ties it to the change of column just
 * made: when that is refused, the place is not written either.
 */
export function placeIssue(issues: IssuesData, orgId: string, issue: IssueRow, cards: IssueRow[], index: number, afterMove = false): boolean {
  const rest = cards.filter((c) => c.id !== issue.id)
  const known = (c: IssueRow) => !!c.key && !c.pending && !c.failed
  const after = rest.slice(0, index).findLast(known)?.id
  const before = rest.slice(index).find(known)?.id
  if (!after && !before) return false
  issues.reorder(orgId, issue.id, { ...(after ? { after } : {}), ...(before ? { before } : {}) }, afterMove)
  return true
}

/**
 * Moves the issue to `index` among `cards` and announces it; `where` says
 * among which ("in Todo"), `how` the direction when the menu asked for one.
 * Returns false when it stays where it is.
 */
export function reorderIssue(issues: IssuesData, orgId: string, issue: IssueRow, cards: IssueRow[], index: number, where: string, how?: 'up' | 'down'): boolean {
  if (cards.findIndex((c) => c.id === issue.id) === index) return false
  if (!placeIssue(issues, orgId, issue, cards, index)) return false
  announce(`Moved ${issue.key} ${how ? `${how} ` : ''}${where}. Now position ${index + 1}.`)
  return true
}

/** Move up and Move down for the issue at `at` of `count`: `step` takes it to its new index. */
export function menuOrder(manual: boolean, at: number, count: number, step: (index: number, how: 'up' | 'down') => void): MenuOrder {
  return {
    manual,
    up: manual && at > 0 ? () => step(at - 1, 'up') : undefined,
    down: manual && at < count - 1 ? () => step(at + 1, 'down') : undefined,
  }
}
