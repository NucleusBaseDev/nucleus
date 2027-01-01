import { useEffect, useId, useState, type KeyboardEvent } from 'react'
import type { AttributeDefJSON } from '../../data/client'
import { MAX_TEXT_VALUE } from '../../data/comments'
import type { IssueRow, ProjectRow } from '../../data/issues'
import { useIssues } from '../../data/issuesHooks'
import { announce } from '../../ui/announce'
import { formatDate } from '../../ui/dates'
import { classes } from '../../ui/classes'
import rowNote from '../../ui/rowNote.module.css'
import attrs from './issue/Attributes.module.css'
import field from '../../ui/field.module.css'
import styles from './CustomAttributes.module.css'

/**
 * The custom attributes that apply to the issue's project (FR-49), after
 * Parent in the attribute sidebar: an input per type (text, number, one of
 * the options, a date, a project member). A value saves when the field is
 * left or Enter is pressed; a value the server refuses reverts and its
 * reason shows under the field. Read-only viewers see the values only.
 */
export function CustomAttributes({ orgId, issue, project, canEdit, className }: { orgId: string; issue: IssueRow; project: ProjectRow; canEdit: boolean; className?: string }) {
  const issues = useIssues()
  const defs = project.attributes ?? []
  const [error, setError] = useState<{ id: string; message: string } | null>(null)
  useEffect(
    () =>
      issues.onEvent((e) => {
        if (e.kind === 'rejected' && !e.create && e.id === issue.id && e.field === 'custom' && e.attribute) setError({ id: e.attribute, message: e.message })
      }),
    [issues, issue.id],
  )
  if (!defs.length) return null
  const set = (d: AttributeDefJSON, value: string | number | null) => {
    setError((cur) => (cur?.id === d.id ? null : cur))
    issues.setAttribute(orgId, issue.id, d.id, value)
    announce(value === null || value === '' ? `${d.name} cleared` : `${d.name} set`)
  }
  return (
    <div className={classes(styles.fields, className)} data-testid="custom-attributes">
      {defs.map((d) => (
        <CustomField key={d.id} def={d} value={issue.custom?.[d.name]} project={project} canEdit={canEdit} onSet={(v) => set(d, v)} error={error?.id === d.id ? error.message : ''} />
      ))}
    </div>
  )
}

/** A value as words, for read-only viewers and names. */
function shown(d: AttributeDefJSON, value: unknown, project: ProjectRow): string {
  if (value === undefined || value === null || value === '') return ''
  if (d.type === 'user') return project.members?.find((m) => m.userId === value)?.username ?? 'Former member'
  if (d.type === 'date' && typeof value === 'string') return formatDate(value)
  return String(value)
}

function CustomField({ def, value, project, canEdit, onSet, error }: {
  def: AttributeDefJSON; value: unknown; project: ProjectRow; canEdit: boolean; onSet: (v: string | number | null) => void; error: string
}) {
  const id = useId()
  const text = value === undefined || value === null ? '' : String(value)
  const words = shown(def, value, project)
  const errorId = `${id}-error`
  const described = error ? { 'aria-describedby': errorId, 'aria-invalid': true as const } : {}
  let control
  if (!canEdit) {
    control = <span className={classes(attrs.value, !words && attrs.faint)} data-testid={`custom-${def.name}-readonly`}>{words || 'None'}</span>
  } else if (def.type === 'select' || def.type === 'user') {
    const options = def.type === 'select' ? def.options.map((o) => ({ value: o, name: o })) : (project.members ?? []).map((m) => ({ value: m.userId, name: m.username }))
    // A user who left the project still shows until changed.
    if (text && !options.some((o) => o.value === text)) options.unshift({ value: text, name: words })
    control = (
      <select id={id} className={field.fieldInput} value={text} onChange={(e) => onSet(e.target.value || null)} data-testid={`custom-${def.name}`} {...described}>
        <option value="">None</option>
        {options.map((o) => (
          <option key={o.value} value={o.value}>
            {o.name}
          </option>
        ))}
      </select>
    )
  } else if (def.type === 'date') {
    control = <input id={id} type="date" className={field.fieldInput} value={text} onChange={(e) => onSet(e.target.value || null)} data-testid={`custom-${def.name}`} {...described} />
  } else {
    // Text and number save on leaving the field (Enter leaves it); a number
    // is checked by the server, which explains a refusal in place.
    const commit = (raw: string) => {
      const v = raw.trim()
      if (v === text) return
      if (!v) return onSet(null)
      onSet(def.type === 'number' && Number.isFinite(Number(v)) ? Number(v) : v)
    }
    const onKey = (e: KeyboardEvent<HTMLInputElement>) => {
      if (e.key === 'Enter') e.currentTarget.blur()
    }
    control = (
      <input
        // Remount on a new value or a new refusal: a refused write can revert
        // in the same render as its optimistic value, leaving text unchanged.
        key={`${text}\u0000${error}`}
        id={id}
        type="text"
        inputMode={def.type === 'number' ? 'decimal' : undefined}
        maxLength={def.type === 'text' ? MAX_TEXT_VALUE : undefined}
        className={field.fieldInput}
        defaultValue={text}
        placeholder="None"
        onBlur={(e) => commit(e.target.value)}
        onKeyDown={onKey}
        data-testid={`custom-${def.name}`}
        {...described}
      />
    )
  }
  return (
    <div className={`${attrs.attr} ${attrs.custom}`}>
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
