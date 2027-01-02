import { Link } from '@tanstack/react-router'
import { useEffect, useRef, useState, type KeyboardEvent } from 'react'
import { createPortal } from 'react-dom'
import { titleProblem, type IssueRow, type ProjectRow } from '../../data/issues'
import { useIssues } from '../../data/issuesHooks'
import { Button } from '../../ui/Button'
import { announce } from '../../ui/announce'
import { PlusIcon } from '../../ui/icons'
import { useToday } from '../../ui/clock'
import { IssueLine } from '../../ui/IssueLine'
import { useAddButton } from '../../ui/useAddButton'
import { issueParts } from './issueParts'
import type { IssueTrail, SubIssueRow } from './hierarchy'
import addField from '../../ui/addField.module.css'
import section from '../../ui/itemSection.module.css'
import rows from '../../ui/rows.module.css'
import rowNote from '../../ui/rowNote.module.css'
import styles from './SubIssues.module.css'

/**
 * The issue view's Sub-issues (FR-42; DESIGN Issue view: shared issue rows
 * under a 64 × 5 progress bar): each sub-issue with its status, priority, due
 * date and assignee, opening it with this issue on the way back
 * (Back returns here). Editors add one inline: Enter creates it and keeps the
 * field for the next, Esc closes the field. Without any, only its add button
 * shows, in `line` (FEN-328).
 */
export function SubIssues({ orgId, issue, project, subs, trail, canEdit, line }: {
  orgId: string
  issue: IssueRow
  project: ProjectRow
  subs: SubIssueRow[]
  trail: IssueTrail
  canEdit: boolean
  /** Its place in the line of add buttons. */
  line: HTMLElement | null
}) {
  const { adding, title, setTitle, error, button, input, open, onKeyDown, onBlur } = useSubIssueField(orgId, project.id, issue.id, subs.length > 0)
  const issues = useIssues()
  const today = useToday()
  const category = (r: SubIssueRow) => project.statuses?.find((s) => s.id === r.statusId)?.category ?? 'unstarted'
  const done = subs.filter((r) => category(r) === 'done').length

  const some = subs.length > 0 || adding || !!error
  const add = canEdit && (
    <span {...button}>
      <Button kind="quiet" size={some ? 'small' : 'normal'} aria-expanded={adding} onClick={open} data-testid="add-sub-issue">
        <PlusIcon size={14} /> Sub-issue
      </Button>
    </span>
  )
  if (!some) return line && createPortal(add, line)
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
        <span className={section.sectionAdd}>{add}</span>
      </div>
      {subs.length > 0 && (
        <ul className={rows.rows} data-testid="sub-issue-list">
          {subs.map((r) => {
            const row = issues.issue(orgId, r.id)
            const { priority, due, assignee } = row ? issueParts(row, project, today) : {}
            return (
              <li key={r.id} className={rows.row} data-testid="sub-issue" data-pending={!r.key || undefined}>
                <IssueLine
                  issueKey={r.key}
                  prefix={project.keyPrefix}
                  title={r.title}
                  status={project.statuses?.find((s) => s.id === r.statusId)}
                  statuses={project.statuses}
                  priority={priority}
                  due={due}
                  assignee={assignee}
                  pending={!r.key}
                  open={r.key ? (main) => <Link {...main} to="/o/$orgId/issue/$issueKey" params={{ orgId, issueKey: r.key! }} state={(s) => ({ ...s, issueTrail: [...trail, issue.key ?? ''] })} /> : undefined}
                />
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
    </section>
  )
}

/** The field that adds a sub-issue: open or closed, its text and keys, and why the last one was refused. `some`: the issue has sub-issues. */
function useSubIssueField(orgId: string, projectId: string, issueId: string, some: boolean) {
  const issues = useIssues()
  const [adding, setAdding] = useState(false)
  const [title, setTitle] = useState('')
  const [error, setError] = useState<string | null>(null)
  const created = useRef(new Set<string>())
  const input = useRef<HTMLInputElement>(null)
  const { props: button, focus: focusButton } = useAddButton(some || adding || !!error)
  const afterPress = useAfterPress()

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
    focusButton()
  }
  const open = () => {
    afterPress.cancel()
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
    if (title.trim()) return
    // With its first field the section goes too: what was pressed stays where it is until it is let go.
    afterPress.run(() => {
      setAdding(false)
      setError(null)
    })
  }
  return { adding, title, setTitle, error, button, input, open, onKeyDown, onBlur }
}

/** Runs something once the mouse button or finger that is down has done its click, or right after this event when none is. */
function useAfterPress() {
  const pressed = useRef(false)
  const waiting = useRef<(() => void) | undefined>(undefined)
  const timer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined)
  useEffect(() => {
    const later = () => {
      timer.current = setTimeout(() => {
        waiting.current?.()
        waiting.current = undefined
      })
    }
    const down = () => { pressed.current = true }
    const up = () => {
      pressed.current = false
      if (waiting.current) later()
    }
    document.addEventListener('mousedown', down, true)
    for (const end of ['mouseup', 'dragend']) document.addEventListener(end, up, true)
    return () => {
      clearTimeout(timer.current)
      document.removeEventListener('mousedown', down, true)
      for (const end of ['mouseup', 'dragend']) document.removeEventListener(end, up, true)
    }
  }, [])
  const cancel = () => {
    clearTimeout(timer.current)
    waiting.current = undefined
  }
  const run = (fn: () => void) => {
    if (pressed.current) waiting.current = fn
    // Once the focus has arrived where it goes: a button that moves with the section then keeps it.
    else timer.current = setTimeout(fn)
  }
  return { run, cancel }
}
