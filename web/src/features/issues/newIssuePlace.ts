import type { Priority } from '../../data/client'
import type { IssuesData } from '../../data/issues'
import type { GroupField, ListGroup } from '../../data/issueView'

/** The board column whose + was pressed: the next new issue gets its value of the grouped field. */
export type NewIssuePlace = { field: GroupField; group: ListGroup; words: string }

/** The column's place for a new issue, with how "New issue …" names it. None without grouping, or for someone who can't be assigned any more. */
export function newIssuePlace(field: GroupField, group: ListGroup): NewIssuePlace | undefined {
  const words = group.left ? undefined : wordsFor(field, group)
  return words ? { field, group, words } : undefined
}

function wordsFor(field: GroupField, { value, name }: ListGroup): string | undefined {
  switch (field) {
    case 'status':
      return `in ${name}`
    case 'type':
      return `of type ${name}`
    case 'assignee':
      return value ? `for ${name}` : 'without an assignee'
    case 'priority':
      return value === 'none' ? 'without a priority' : `with ${name} priority`
    case 'label':
      return value ? `with label ${name}` : 'without a label'
  }
  return undefined
}

/** Creates the issue, with the value of `place`, and returns its id. */
export function createIssueIn(issues: IssuesData, orgId: string, projectId: string, title: string, place?: NewIssuePlace): string {
  const value = place?.group.value ?? ''
  const fields = place?.field === 'status' ? { statusId: value } : place?.field === 'type' ? { typeId: value } : place?.field === 'priority' ? { priority: value as Priority } : undefined
  const id = issues.createIssue(orgId, projectId, title, undefined, undefined, undefined, fields)
  // A new issue takes no assignee or label: they follow it through the queue.
  if (value && place?.field === 'assignee') issues.setAssignee(orgId, id, value)
  if (value && place?.field === 'label') issues.changeLabels(orgId, id, [value], [])
  return id
}
