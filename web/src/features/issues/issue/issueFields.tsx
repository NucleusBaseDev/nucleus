import type { ReactNode } from 'react'
import type { IssueRow, ProjectRow } from '../../../data/issues'
import { CustomAttribute } from '../CustomAttributes'
import { AssigneeField, ClaimField, DueField, LabelsField, ParentField, PriorityField, StatusField, TypeField } from './AttributeFields'
import type { AttributeFieldProps } from './attributeTrigger'
import { StatusStep } from './StatusStep'
import type { Foldable } from './useFoldedFields'

type Shown = AttributeFieldProps & { confirmed: boolean; statusAbove?: boolean }

/** A field with what draws it. */
export type IssueField = Foldable & { node: ReactNode }

/**
 * The issue's own fields in the order Status, Priority, Assignee, Type, Claimed
 * by, Labels, Due date, Parent (EXPERIENCE Attribute sidebar). Each opens a
 * picker by click or its key (S, P, A, T, L, D) for editors; read-only roles
 * see the values only. `statusAbove`: the status stands over the title, so the
 * chips leave it out.
 */
export function issueFields({ confirmed, statusAbove, ...props }: Shown): IssueField[] {
  const { issue, chips, canEdit } = props
  const claim = issue.claim
  const status = !chips && canEdit ? <StatusStep {...props} confirmed={confirmed} /> : <StatusField {...props} />
  return [
    ...(chips && statusAbove ? [] : [{ id: 'status', stays: true, filled: true, node: status }]),
    { id: 'priority', stays: true, filled: issue.priority !== 'none', node: <PriorityField {...props} /> },
    { id: 'assignee', stays: true, filled: !!issue.assigneeId, node: <AssigneeField {...props} /> },
    { id: 'type', filled: !!issue.typeId, node: <TypeField {...props} /> },
    // Nothing to fill in: who works on an issue claims it.
    ...(claim ? [{ id: 'claim', filled: true, node: <ClaimField chips={chips} claim={claim} /> }] : []),
    { id: 'labels', filled: !!issue.labelIds?.length, node: <LabelsField {...props} /> },
    { id: 'due', filled: !!issue.dueDate, node: <DueField {...props} /> },
    { id: 'parent', filled: !!issue.parentId, node: <ParentField {...props} /> },
  ]
}

/** The custom attributes that apply to the issue's project, which follow Parent. */
export function customFields({ orgId, issue, project, canEdit }: { orgId: string; issue: IssueRow; project: ProjectRow; canEdit: boolean }): IssueField[] {
  return (project.attributes ?? []).map((def) => {
    const value = issue.custom?.[def.name]
    return {
      id: `custom:${def.id}`,
      filled: value !== undefined && value !== null && value !== '',
      node: <CustomAttribute orgId={orgId} issue={issue} project={project} def={def} canEdit={canEdit} />,
    }
  })
}
