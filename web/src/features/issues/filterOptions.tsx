import type { ReactNode } from 'react'
import { PRIORITY_NAME } from '../../data/client'
import { personName } from '../../data/issuePeople'
import type { ProjectRow } from '../../data/issues'
import { DUE_FILTERS, DUE_NAME, NONE, orderStatuses, orderTypes, PRIORITY_GROUPS, type FilterKey } from '../../data/issueView'
import { LabelDot } from '../../ui/LabelDot'
import { PriorityIcon } from '../../ui/PriorityIcon'
import { StatusIcon } from '../../ui/StatusIcon'
import { statusLook } from '../../ui/statusLook'
import { Avatar } from '../../ui/Avatar'

export type Option = { value: string; name: string; icon?: ReactNode }

/**
 * The choices of one filter, in the order the project lists them. People whose
 * account is deactivated are offered only while `chosen` (an address) has them.
 */
export function filterOptions(key: FilterKey, p: ProjectRow, chosen: string[]): Option[] {
  switch (key) {
    case 'status':
      return orderStatuses(p.statuses ?? []).map((s) => ({ value: s.id, name: s.name, icon: <StatusIcon {...statusLook(s, p.statuses)} label={null} /> }))
    case 'type':
      return orderTypes(p.types ?? []).map((t) => ({ value: t.id, name: t.name }))
    case 'assignee':
      return [
        { value: NONE, name: 'Unassigned', icon: <Avatar name="" userId="" /> },
        ...(p.members ?? []).map((m) => ({ value: m.userId, name: m.username, icon: <Avatar name={m.username} userId={m.userId} /> })),
        ...(p.deactivatedMembers ?? []).filter((m) => chosen.includes(m.userId)).map((m) => ({ value: m.userId, name: personName(p, m.userId) ?? m.username, icon: <Avatar name={m.username} userId={m.userId} deactivated /> })),
      ]
    case 'priority':
      return PRIORITY_GROUPS.map((v) => ({ value: v, name: PRIORITY_NAME[v], icon: <PriorityIcon priority={v} label={null} /> }))
    case 'label':
      return [...(p.labels ?? []).map((l) => ({ value: l.id, name: l.name, icon: <LabelDot color={l.color} /> })), { value: NONE, name: 'No label' }]
    case 'due':
      return DUE_FILTERS.map((d) => ({ value: d, name: DUE_NAME[d] }))
  }
}
