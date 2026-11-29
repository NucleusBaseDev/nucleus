import { Link } from '@tanstack/react-router'
import { useEffect, useLayoutEffect, useRef, useState, type FormEvent, type RefObject } from 'react'
import { ApiError } from '../../data/client'
import { titleProblem, type IssueRow, type ProjectRow } from '../../data/issues'
import { useIssueList, useIssues, useIssuesVersion } from '../../data/issuesHooks'
import { announce } from '../../ui/announce'
import { BrandedLoader } from '../../ui/BrandedLoader'
import { useHeadingFocus } from '../../ui/focus'
import { PlusIcon } from '../../ui/icons'
import { useShortcuts } from '../../ui/shortcuts'
import { StatusIcon } from '../../ui/StatusIcon'
import { useCappedField } from '../../ui/useCappedField'
import { useKbContext } from '../kb/context'
import { useProjectByKey } from './hooks'
import { ProjectTile } from './ProjectTile'
import { saveListScroll, setReturnFocus, takeListScroll, takeReturnFocus } from './route'
import { changeStatus, useCelebrating } from './status'
import { StatusMenu } from './StatusMenu'
import './issues.css'

/**
 * A project's issue list (`mockups/key-board.html` list; DESIGN Board &
 * list → List): grouped by status in category order, then rank, newest
 * first within a group; empty groups collapse to one line. Quick-add at the
 * top (`C` focuses it; Enter creates and keeps focus for the next).
 */
export function ProjectScreen({ projectKey }: { projectKey: string }) {
  const { project, pending } = useProjectByKey(projectKey)
  if (!project) {
    if (pending) return <BrandedLoader />
    return (
      <div className="kb-state" data-testid="route">
        Not found or no access.
      </div>
    )
  }
  return <ProjectList project={project} />
}

function ProjectList({ project }: { project: ProjectRow }) {
  const { orgId } = useKbContext()
  const issues = useIssues()
  useIssuesVersion()
  const { query, model, project: row } = useIssueList(orgId, project.id)
  const heading = useRef<HTMLHeadingElement>(null)
  const quickAdd = useRef<HTMLInputElement>(null)
  const [errors, setErrors] = useState<Record<string, string>>({})
  useHeadingFocus(heading)
  useShortcuts({ c: () => quickAdd.current?.focus() })

  // A refused status change snaps back (the data layer) with its reason inline.
  useEffect(
    () =>
      issues.onEvent((e) => {
        if (e.kind === 'rejected' && !e.create && e.orgId === orgId) setErrors((m) => ({ ...m, [e.id]: `Couldn’t change ${e.title || 'the issue'}. ${e.message}` }))
      }),
    [issues, orgId],
  )

  // Back from an issue: the list's scroll and the originating row return.
  const ready = !!model
  useLayoutEffect(() => {
    if (!ready) return
    const top = takeListScroll(project.keyPrefix)
    const box = document.getElementById('content')
    if (box && top !== undefined) box.scrollTop = top
    const id = takeReturnFocus()
    if (id) document.querySelector<HTMLElement>(`[data-issue-id="${id}"] .issue-row-main`)?.focus({ preventScroll: true })
  }, [ready, project.keyPrefix])

  const p = row ?? project
  if (query.isError) {
    const gone = query.error instanceof ApiError && query.error.code === 'not_found'
    return (
      <div className="kb-state" data-testid="route">
        {gone ? 'Not found or no access.' : 'This project could not be loaded.'}
      </div>
    )
  }
  return (
    <section className="project" data-testid="project" aria-labelledby="project-title">
      <header className="project-head">
        <p className="project-eyebrow">
          <ProjectTile projectId={p.id} size={18} />
          <code>{p.keyPrefix}</code> · {issues.openCount(orgId, p.id)} open
        </p>
        <h1 className="project-title" id="project-title" ref={heading} tabIndex={-1}>
          {p.name}
        </h1>
      </header>
      <QuickAdd ref={quickAdd} project={p} />
      {!model ? (
        <BrandedLoader />
      ) : (
        <div className="issue-groups" data-testid="issue-list">
          {model.groups.map((g) => (
            <section key={g.status.id} className="issue-group" data-empty={g.issues.length ? undefined : ''} aria-labelledby={`group-${g.status.id}`}>
              <h2 className="group-head" id={`group-${g.status.id}`}>
                <StatusIcon category={g.status.category} label={null} />
                <span className="group-name">{g.status.name}</span>
                <span className="group-count">{g.issues.length}</span>
              </h2>
              {g.issues.length > 0 && (
                <ul className="issue-rows">
                  {g.issues.map((i) => (
                    <IssueListRow key={i.id} issue={i} project={p} error={errors[i.id]} onStatus={() => setErrors((m) => without(m, i.id))} />
                  ))}
                </ul>
              )}
            </section>
          ))}
        </div>
      )}
    </section>
  )
}

function without(m: Record<string, string>, id: string) {
  const next = { ...m }
  delete next[id]
  return next
}

function QuickAdd({ ref, project }: { ref: RefObject<HTMLInputElement | null>; project: ProjectRow }) {
  const { orgId } = useKbContext()
  const issues = useIssues()
  const [title, setTitle] = useState('')
  const [problem, setProblem] = useState<string | null>(null)
  const capped = useCappedField('title', title, (v) => {
    setTitle(v)
    setProblem(null)
  })
  const message = capped.problem ?? problem
  const submit = (e: FormEvent) => {
    e.preventDefault()
    if (!title.trim()) return
    const p = titleProblem(title)
    if (p) {
      setProblem(p)
      announce(p, 'assertive')
      return
    }
    issues.createIssue(orgId, project.id, title)
    setTitle('')
    setProblem(null)
    capped.clear()
    ref.current?.focus()
  }
  return (
    <form className="quick-add" onSubmit={submit} data-testid="quick-add-form">
      <PlusIcon size={16} />
      <input
        ref={ref}
        className="quick-add-input"
        {...capped.props}
        onKeyDown={(e) => {
          if (e.key === 'Escape' && !e.nativeEvent.isComposing) {
            e.preventDefault()
            e.currentTarget.blur()
          }
        }}
        placeholder="New issue"
        aria-label={`New issue title, in ${project.name}`}
        aria-keyshortcuts="C"
        aria-describedby={message ? 'quick-add-error' : undefined}
        autoComplete="off"
        enterKeyHint="done"
        data-testid="quick-add"
      />
      <span className="quick-add-caps" aria-hidden="true">
        <kbd>C</kbd>
        <kbd>↵</kbd>
      </span>
      {message && (
        <p className="quick-add-error" id="quick-add-error" data-testid="quick-add-error">
          {message}
        </p>
      )}
    </form>
  )
}

function IssueListRow({ issue, project, error, onStatus }: { issue: IssueRow; project: ProjectRow; error?: string; onStatus: () => void }) {
  const { orgId } = useKbContext()
  const issues = useIssues()
  const celebrate = useCelebrating(issue.id)
  const status = project.statuses?.find((s) => s.id === issue.statusId)
  const type = project.types?.find((t) => t.id === issue.typeId)
  const failed = issue.failed ? issues.failedFor(issue.id) : undefined
  const confirmed = !!issue.key && !issue.pending && !issue.failed

  const key = issue.key ? (
    <span className="issue-key">{issue.key}</span>
  ) : (
    <span className="issue-key issue-key-pending" aria-label="saving">
      {project.keyPrefix}-…
    </span>
  )
  const body = (
    <>
      {key}
      <span className="issue-title">{issue.title}</span>
      {issue.pending && (
        <span className="issue-saving" aria-hidden="true">
          Saving<i />
        </span>
      )}
      {type && <span className="issue-type">{type.name}</span>}
    </>
  )
  return (
    <li
      className="issue-row"
      data-issue-id={issue.id}
      data-pending={issue.pending ? '' : undefined}
      data-failed={issue.failed ? '' : undefined}
      data-category={status?.category}
      data-testid="issue-row"
    >
      <div className="issue-row-line">
        {status && project.statuses && (
          <StatusMenu
            statuses={project.statuses}
            current={issue.statusId}
            onChoose={(s) => {
              onStatus()
              changeStatus(issues, orgId, issue, project, s)
            }}
          >
            <button type="button" className="status-btn" data-celebrate={celebrate ? '' : undefined} aria-label={`Status: ${status.name}, change status`} data-testid="status-button">
              <StatusIcon category={status.category} label={null} />
            </button>
          </StatusMenu>
        )}
        {confirmed ? (
          <Link
            to="/o/$orgId/issue/$issueKey"
            params={{ orgId, issueKey: issue.key! }}
            className="issue-row-main"
            onClick={() => {
              saveListScroll(project.keyPrefix)
              setReturnFocus(issue.id)
            }}
          >
            {body}
          </Link>
        ) : (
          <span className="issue-row-main">{body}</span>
        )}
      </div>
      {failed && (
        <p className="row-note row-failed" data-testid="failed-row">
          <span>Couldn’t save {issue.title}.</span>
          <button type="button" className="tree-note-btn" onClick={() => issues.retry(failed.commandId)}>
            Retry
          </button>
          <button type="button" className="tree-note-btn" onClick={() => issues.discard(failed.commandId)}>
            Discard
          </button>
        </p>
      )}
      {error && (
        <p className="row-note row-error" data-testid="row-error">
          {error}
        </p>
      )}
    </li>
  )
}
