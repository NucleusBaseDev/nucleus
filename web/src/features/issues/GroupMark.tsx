import type { GroupField, ListGroup } from '../../data/issueView'
import { PriorityIcon } from '../../ui/PriorityIcon'
import { StatusIcon } from '../../ui/StatusIcon'
import { LabelDot } from '../../ui/LabelDot'
import { Avatar } from './IssueAtoms'

/** The glyph beside a group's or column's name: its status, priority, person or label colour (decorative; the name is written beside it). */
export function GroupMark({ group, field }: { group: ListGroup; field: GroupField }) {
  if (field === 'status' && group.status) return <StatusIcon category={group.status.category} label={null} />
  if (field === 'priority' && group.priority) return <PriorityIcon priority={group.priority} label={null} />
  if (field === 'assignee') return <Avatar name={group.value ? group.name : ''} userId={group.value} deactivated={group.deactivated} />
  if (field === 'label' && group.label) return <LabelDot color={group.label.color} />
  return null
}
