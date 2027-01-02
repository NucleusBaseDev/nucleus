import { useEffect, useId, useLayoutEffect, useRef, useState, type KeyboardEvent } from 'react'
import type { AttributeDefJSON } from '../../data/client'
import { MAX_TEXT_VALUE } from '../../data/comments'
import { personName } from '../../data/issuePeople'
import type { IssueRow, ProjectRow } from '../../data/issues'
import { useIssues } from '../../data/issuesHooks'
import { announce } from '../../ui/announce'
import { DatePicker } from '../../ui/DatePicker'
import { DateText } from '../../ui/DateText'
import { classes } from '../../ui/classes'
import { Select } from '../../ui/Select'
import rowNote from '../../ui/rowNote.module.css'
import attrs from './issue/Attributes.module.css'
import field from '../../ui/field.module.css'
import styles from './CustomAttributes.module.css'

/**
 * A custom attribute of an issue (FR-49): an input per type (text, number, one
 * of the options, a date, a project member). A value saves when the field is
 * left, Enter is pressed or the column goes away, as on a tablet that is made
 * as narrow as a phone; a value the server refuses reverts and its reason
 * shows under the field. Read-only viewers see the value only.
 */
export function CustomAttribute({ orgId, issue, project, def, canEdit }: { orgId: string; issue: IssueRow; project: ProjectRow; def: AttributeDefJSON; canEdit: boolean }) {
  const issues = useIssues()
  const [error, setError] = useState('')
  useEffect(
    () =>
      issues.onEvent((e) => {
        if (e.kind === 'rejected' && !e.create && e.id === issue.id && e.field === 'custom' && e.attribute === def.id) setError(e.message)
      }),
    [issues, issue.id, def.id],
  )
  const set = (value: string | number | null) => {
    setError('')
    issues.setAttribute(orgId, issue.id, def.id, value)
    announce(value === null || value === '' ? `${def.name} cleared` : `${def.name} set`)
  }
  return <CustomField def={def} value={issue.custom?.[def.name]} project={project} canEdit={canEdit} onSet={set} error={error} />
}

/** A value as words, for names. */
function shown(d: AttributeDefJSON, value: unknown, project: ProjectRow): string {
  if (value === undefined || value === null || value === '') return ''
  if (d.type === 'user') return personName(project, value) ?? 'Former member'
  return String(value)
}

function CustomField({ def, value, project, canEdit, onSet, error }: {
  def: AttributeDefJSON; value: unknown; project: ProjectRow; canEdit: boolean; onSet: (v: string | number | null) => void; error: string
}) {
  const id = useId()
  const text = value === undefined || value === null ? '' : String(value)
  const words = shown(def, value, project)
  const errorId = `${id}-error`
  const describedBy = error ? errorId : undefined
  const shared = { id, 'aria-describedby': describedBy, 'data-testid': `custom-${def.name}` }
  // Text and number save on leaving the field (Enter leaves it); a number
  // is checked by the server, which explains a refusal in place.
  const commit = (raw: string) => {
    const v = raw.trim()
    if (v === text) return
    if (!v) return onSet(null)
    onSet(def.type === 'number' && Number.isFinite(Number(v)) ? Number(v) : v)
  }
  const typing = useRef<HTMLInputElement>(null)
  const leave = useRef(() => {})
  useLayoutEffect(() => { leave.current = () => { if (typing.current) commit(typing.current.value) } })
  // A field that is removed gets no blur.
  useLayoutEffect(() => () => leave.current(), [])
  let control
  if (!canEdit) {
    control = <span className={classes(attrs.value, !words && attrs.faint)} data-testid={`custom-${def.name}-readonly`}>{def.type === 'date' && text ? <DateText date={text} /> : words || 'None'}</span>
  } else if (def.type === 'select' || def.type === 'user') {
    const options = def.type === 'select' ? def.options.map((o) => ({ value: o, label: o })) : (project.members ?? []).map((m) => ({ value: m.userId, label: m.username }))
    // A user who left the project still shows until changed.
    if (text && !options.some((o) => o.value === text)) options.unshift({ value: text, label: words })
    control = <Select {...shared} invalid={!!error} options={[{ value: '', label: 'None' }, ...options]} value={text} onChange={(v) => onSet(v || null)} />
  } else if (def.type === 'date') {
    control = <DatePicker {...shared} invalid={!!error} placeholder="None" value={text} onChange={(v) => onSet(v || null)} />
  } else {
    const onKey = (e: KeyboardEvent<HTMLInputElement>) => {
      if (e.key === 'Enter') e.currentTarget.blur()
    }
    control = (
      <input
        // Remount on a new value or a new refusal: a refused write can revert
        // in the same render as its optimistic value, leaving text unchanged.
        key={`${text}\u0000${error}`}
        ref={typing}
        {...shared}
        aria-invalid={!!error || undefined}
        type="text"
        inputMode={def.type === 'number' ? 'decimal' : undefined}
        maxLength={def.type === 'text' ? MAX_TEXT_VALUE : undefined}
        className={field.fieldInput}
        defaultValue={text}
        placeholder="None"
        onBlur={(e) => commit(e.target.value)}
        onKeyDown={onKey}
      />
    )
  }
  return (
    <div className={`${attrs.attr} ${attrs.custom} ${styles.field}`} data-testid="custom-attribute">
      {canEdit ? <label className={attrs.label} data-testid="attr-label" htmlFor={id}>{def.name}</label> : <span className={attrs.label} data-testid="attr-label">{def.name}</span>}
      {control}
      {error && (
        <p className={`${rowNote.note} ${rowNote.error} ${styles.error}`} id={errorId} role="alert" data-testid={`custom-${def.name}-error`}>
          {error}
        </p>
      )}
    </div>
  )
}
