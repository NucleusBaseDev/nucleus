import { Link } from '@tanstack/react-router'
import { useEffect, useRef, useState, type KeyboardEvent } from 'react'
import { titleProblem, type IssueRow, type ProjectRow } from '../../data/issues'
import { useIssues } from '../../data/issuesHooks'
import { Button } from '../../ui/Button'
import { announce } from '../../ui/announce'
import { PlusIcon } from '../../ui/icons'
import { StatusIcon } from '../../ui/StatusIcon'
import type { IssueTrail, SubIssueRow } from './hierarchy'
import addField from '../../ui/addField.module.css'
import section from '../../ui/itemSection.module.css'
import rowNote from '../../ui/rowNote.module.css'
import related from './relatedIssues.module.css'
import styles from './SubIssues.module.css'

/**
 * The issue view's Sub-issues (FR-42; DESIGN Issue view: a rounded list with
 * hairline separators and a 64 × 5 progress bar): each sub-issue with its
 * status icon, key and title, opening it with this issue on the way back
 * (Back returns here). Editors add one inline: Enter creates it and keeps the
 * field for the next, Esc closes the field.
 */
export function SubIssues({ orgId, issue, project, subs, trail, canEdit }: {
  orgId: string
  issue: IssueRow
  project: ProjectRow
  subs: SubIssueRow[]
  trail: IssueTrail
  canEdit: boolean
}) {
  const { adding, title, setTitle, error, opener, input, open, onKeyDown, onBlur } = useSubIssueField(orgId, project.id, issue.id)
  const category = (r: SubIssueRow) => project.statuses?.find((s) => s.id === r.statusId)?.category ?? 'unstarted'
  const done = subs.filter((r) => category(r) === 'done').length

  if (!subs.length && !canEdit) return null
  return (
    <section className={styles.section} aria-labelledby="sub-issues-label" data-testid="sub-issues">
      <div className={section.sectionHead}>
        <h2 className={section.sectionLabel} id="sub-issues-label">
          Sub-issues <span className={section.sectionCount}>{subs.length}</span>
        </h2>
        {subs.length > 0 && (
          <span className={styles.progress} role="img" aria-label={`${done} of ${subs.length} done`} data-testid="sub-issues-progress">
            <i style={{ width: `${(done / subs.length) * 100}%` }} />
          </span>
        )}
        {canEdit && (
          <Button
            ref={opener}
            kind="quiet"
            size="small"
            className={section.sectionAdd}
            aria-expanded={adding}
            onClick={open}
            data-testid="add-sub-issue"
          >
            <PlusIcon size={13} /> Add sub-issue
          </Button>
        )}
      </div>
      {subs.length > 0 && (
        <ul className={related.list} data-testid="sub-issue-list">
          {subs.map((r) => {
            const content = (
              <>
                <StatusIcon category={category(r)} label={project.statuses?.find((s) => s.id === r.statusId)?.name ?? null} size={14} />
                <span className={related.key}>{r.key ?? '…'}</span>
                <span className={related.title}>{r.title}</span>
              </>
            )
            return (
              <li key={r.id} className={related.item} data-testid="sub-issue" data-pending={!r.key || undefined}>
                {r.key ? (
                  <Link className={related.link} data-focus-ring="inset" to="/o/$orgId/issue/$issueKey" params={{ orgId, issueKey: r.key }} state={(s) => ({ ...s, issueTrail: [...trail, issue.key ?? ''] })}>
                    {content}
                  </Link>
                ) : (
                  <span className={related.link} data-focus-ring="inset">{content}</span>
                )}
              </li>
            )
          })}
        </ul>
      )}
      {adding && (
        <div className={`${addField.field} ${styles.add}`} data-focus-ring="within">
          <PlusIcon size={16} />
          <input
            ref={input}
            className={addField.input}
            data-focus-ring="none"
            value={title}
            placeholder="Sub-issue title"
            aria-label="New sub-issue title"
            aria-invalid={!!error || undefined}
            maxLength={200}
            onChange={(e) => setTitle(e.target.value)}
            onKeyDown={onKeyDown}
            onBlur={onBlur}
            data-testid="sub-issue-input"
          />
        </div>
      )}
      {error && (
        <p className={`${rowNote.note} ${rowNote.error} ${styles.error}`} role="status" data-testid="sub-issue-error">
          {error}
        </p>
      )}
      {!subs.length && !adding && <p className={section.sectionNote}>No sub-issues yet.</p>}
    </section>
  )
}

/** The field that adds a sub-issue: open or closed, its text and keys, and why the last one was refused. */
function useSubIssueField(orgId: string, projectId: string, issueId: string) {
  const issues = useIssues()
  const [adding, setAdding] = useState(false)
  const [title, setTitle] = useState('')
  const [error, setError] = useState<string | null>(null)
  const created = useRef(new Set<string>())
  const opener = useRef<HTMLButtonElement>(null)
  const input = useRef<HTMLInputElement>(null)

  useEffect(
    () =>
      issues.onEvent((e) => {
        if (e.kind === 'rejected' && e.create && created.current.has(e.id)) {
          const text = `Couldn’t add ${e.title}. ${e.message}`
          setError(text)
          announce(text, 'assertive')
        }
      }),
    [issues],
  )

  const add = () => {
    const problem = titleProblem(title)
    if (problem) {
      setError(problem)
      return
    }
    setError(null)
    created.current.add(issues.createIssue(orgId, projectId, title, issueId))
    announce(`Added sub-issue ${title.trim()}`)
    setTitle('')
  }
  const close = () => {
    setAdding(false)
    setTitle('')
    setError(null)
    opener.current?.focus()
  }
  const open = () => {
    setAdding(true)
    requestAnimationFrame(() => input.current?.focus())
  }
  const onKeyDown = (e: KeyboardEvent) => {
    if (e.key === 'Enter' && !e.nativeEvent.isComposing) {
      e.preventDefault()
      add()
    } else if (e.key === 'Escape') {
      e.preventDefault()
      e.stopPropagation()
      close()
    }
  }
  const onBlur = () => {
    if (!title.trim()) {
      setAdding(false)
      setError(null)
    }
  }
  return { adding, title, setTitle, error, opener, input, open, onKeyDown, onBlur }
}
