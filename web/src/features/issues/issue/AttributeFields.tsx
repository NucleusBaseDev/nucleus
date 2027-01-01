import type { ReactNode } from 'react'
import { PRIORITY_NAME, type Priority } from '../../../data/client'
import { orderTypes } from '../../../data/issues'
import { useToday } from '../../../ui/clock'
import { useDueWords } from '../../../ui/useDueWords'
import { FilterPicker } from '../../../ui/FilterPicker'
import { PickerMenu } from '../../../ui/PickerMenu'
import { PriorityIcon } from '../../../ui/PriorityIcon'
import { StatusIcon } from '../../../ui/StatusIcon'
import { statusLook } from '../../../ui/statusLook'
import { StatusMenu } from '../../../ui/StatusMenu'
import { assigneeDeactivated, assigneeName } from '../../../data/issuePeople'
import { assigneeOptions, issueLabels, labelOptions, overdue, priorityOptions } from '../attributes'
import { DuePicker } from '../DuePicker'
import { Avatar } from '../../../ui/Avatar'
import { LabelChip } from '../../../ui/LabelChip'
import { DueText } from '../../../ui/DueText'
import { useCelebrating } from '../status'
import { openState, triggerProps, type AttributeFieldProps } from './attributeTrigger'
import type { Picker } from './useAttributePicker'
import { classes } from '../../../ui/classes'
import statusStyles from '../../../ui/StatusIcon.module.css'
import styles from './Attributes.module.css'

/**
 * The issue's attributes in the order Assignee, Status, Type, Priority, Labels,
 * Due date, Parent (EXPERIENCE Attribute sidebar). Each opens a picker by click
 * or its key (A, S, T, P, L, D) for editors; read-only roles see the values only.
 */
export function AttributeFields(props: AttributeFieldProps) {
  return (
    <>
      <AssigneeField {...props} />
      <StatusField {...props} />
      <TypeField {...props} />
      <PriorityField {...props} />
      <LabelsField {...props} />
      <DueField {...props} />
      <ParentField {...props} />
    </>
  )
}

/** An attribute's label (sidebar only) and value. */
function Body({ chips, label, faint = false, children }: { chips: boolean; label: string; faint?: boolean; children: ReactNode }) {
  return (
    <>
      {!chips && <span className={styles.label} data-testid="attr-label">{label}</span>}
      <span className={classes(styles.value, faint && styles.faint)}>{children}</span>
    </>
  )
}

/** An attribute that can't be changed here. */
function ReadOnly({ chips, which, extra, children }: { chips: boolean; which: Picker; extra?: Record<string, string | undefined>; children: ReactNode }) {
  return (
    <span className={chips ? styles.chip : styles.attr} data-testid={`issue-${which}-readonly`} {...extra}>
      {children}
    </span>
  )
}

function AssigneeField(props: AttributeFieldProps) {
  const { issue, project, canEdit, chips, choose } = props
  const assignee = assigneeName(issue, project)
  const body = (
    <Body chips={chips} label="Assignee" faint={!assignee}>
      <Avatar name={assignee} userId={issue.assigneeId ?? ''} deactivated={assigneeDeactivated(issue, project)} />
      {assignee || 'Unassigned'}
    </Body>
  )
  if (!canEdit) return <ReadOnly chips={chips} which="assignee">{body}</ReadOnly>
  return (
    <FilterPicker
      label="Assignee"
      testId="assignee-picker"
      placeholder="Filter people"
      empty="No one matches."
      options={assigneeOptions(project)}
      selected={[issue.assigneeId ?? '']}
      onChoose={choose.assignee}
      {...openState(props, 'assignee')}
    >
      <button type="button" {...triggerProps(props, 'assignee', 'A', assignee || 'Unassigned')}>
        {body}
      </button>
    </FilterPicker>
  )
}

function StatusField(props: AttributeFieldProps) {
  const { issue, project, canEdit, chips, choose } = props
  const celebrate = useCelebrating(issue.id)
  const status = project.statuses?.find((s) => s.id === issue.statusId)
  if (!status) return null
  const body = (
    <Body chips={chips} label="Status">
      <span className={statusStyles.glyph}>
        <StatusIcon {...statusLook(status, project.statuses)} label={null} />
      </span>
      {status.name}
    </Body>
  )
  if (!canEdit || !project.statuses) return <ReadOnly chips={chips} which="status" extra={{ 'data-category': status.category }}>{body}</ReadOnly>
  return (
    <StatusMenu
      statuses={project.statuses}
      current={issue.statusId}
      onChoose={choose.status}
      {...openState(props, 'status')}
      triggerProps={triggerProps(props, 'status', 'S', status.name, { 'data-category': status.category, 'data-celebrate': celebrate ? '' : undefined })}
    >
      {body}
    </StatusMenu>
  )
}

function TypeField(props: AttributeFieldProps) {
  const { issue, project, canEdit, chips, choose } = props
  const name = project.types?.find((t) => t.id === issue.typeId)?.name ?? (chips ? 'No type' : '—')
  const body = <Body chips={chips} label="Type">{name}</Body>
  if (!canEdit || !project.types?.length) return <ReadOnly chips={chips} which="type">{body}</ReadOnly>
  return (
    <PickerMenu
      label="Type"
      testId="type-menu"
      options={orderTypes(project.types).map((t) => ({ value: t.id, name: t.name }))}
      current={issue.typeId}
      onChoose={choose.type}
      {...openState(props, 'type')}
      triggerProps={triggerProps(props, 'type', 'T', name)}
    >
      {body}
    </PickerMenu>
  )
}

function PriorityField(props: AttributeFieldProps) {
  const { issue: { priority }, canEdit, chips, choose } = props
  const none = priority === 'none'
  const body = (
    <Body chips={chips} label="Priority" faint={none}>
      <PriorityIcon priority={priority} label={null} />
      {none ? (chips ? 'Priority: None' : 'None') : PRIORITY_NAME[priority]}
    </Body>
  )
  if (!canEdit) return <ReadOnly chips={chips} which="priority">{body}</ReadOnly>
  return (
    <PickerMenu
      label="Priority"
      testId="priority-menu"
      options={priorityOptions()}
      current={priority}
      onChoose={(p) => choose.priority(p as Priority)}
      {...openState(props, 'priority')}
      triggerProps={triggerProps(props, 'priority', 'P', none ? 'None' : PRIORITY_NAME[priority])}
    >
      {body}
    </PickerMenu>
  )
}

function LabelsField(props: AttributeFieldProps) {
  const { issue, project, canEdit, chips, choose } = props
  const labels = issueLabels(issue, project)
  const body = (
    <Body chips={chips} label="Labels" faint={!labels.length}>
      {labels.length ? <span className={styles.labels}>{labels.map((l) => <LabelChip key={l.id} label={l} />)}</span> : chips ? 'No labels' : 'None'}
    </Body>
  )
  if (!canEdit) return <ReadOnly chips={chips} which="labels">{body}</ReadOnly>
  return (
    <FilterPicker
      label="Labels"
      testId="labels-picker"
      placeholder="Filter labels"
      empty={project.labels?.length ? 'No labels match.' : 'This project has no labels yet.'}
      options={labelOptions(project)}
      selected={labels.map((l) => l.id)}
      multiple
      onChoose={choose.label}
      {...openState(props, 'labels')}
    >
      <button type="button" {...triggerProps(props, 'labels', 'L', labels.length ? labels.map((l) => l.name).join(', ') : 'None')}>
        {body}
      </button>
    </FilterPicker>
  )
}

function DueField(props: AttributeFieldProps) {
  const { issue, project, canEdit, chips, choose } = props
  const due = issue.dueDate ?? ''
  const late = overdue(issue, project, useToday())
  const words = useDueWords(due, late)
  const extra = { 'data-overdue': late ? '' : undefined }
  const body = (
    <Body chips={chips} label="Due date" faint={!due}>
      {due ? <DueText date={due} late={late} /> : chips ? 'No due date' : 'None'}
    </Body>
  )
  if (!canEdit) return <ReadOnly chips={chips} which="due" extra={extra}>{body}</ReadOnly>
  return (
    <DuePicker value={due} onChoose={choose.due} {...openState(props, 'due')}>
      <button type="button" {...triggerProps(props, 'due', 'D', words || 'None', extra)}>
        {body}
      </button>
    </DuePicker>
  )
}

function ParentField(props: AttributeFieldProps) {
  const { issue, canEdit, chips, choose, parent, parentOptions } = props
  const body = (
    <Body chips={chips} label="Parent" faint={!parent}>
      {parent ? (
        <>
          <span className={styles.parentKey}>{parent.key}</span> <span>{parent.title}</span>
        </>
      ) : chips ? 'No parent' : 'None'}
    </Body>
  )
  if (!canEdit) return <ReadOnly chips={chips} which="parent">{body}</ReadOnly>
  return (
    <FilterPicker
      label="Parent"
      testId="parent-picker"
      placeholder="Key or title"
      empty="No issues match."
      options={parentOptions}
      selected={[issue.parentId ?? '']}
      onChoose={choose.parent}
      {...openState(props, 'parent')}
    >
      <button type="button" {...triggerProps(props, 'parent', '', parent ? `${parent.key} ${parent.title}` : 'None')}>
        {body}
      </button>
    </FilterPicker>
  )
}
