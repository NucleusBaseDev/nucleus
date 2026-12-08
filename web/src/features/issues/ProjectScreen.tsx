import { Link } from '@tanstack/react-router'
import { useEffect, useLayoutEffect, useRef, useState, type FormEvent, type RefObject } from 'react'
import { useCan } from '../../data/access'
import { ApiError, PRIORITY_NAME } from '../../data/client'
import { titleProblem, type IssueRow, type ProjectRow } from '../../data/issues'
import { useIssueList, useIssues, useIssuesVersion } from '../../data/issuesHooks'
import { announce } from '../../ui/announce'
import { BrandedLoader } from '../../ui/BrandedLoader'
import { useHeadingFocus } from '../../ui/focus'
import { PlusIcon } from '../../ui/icons'
import { PriorityIcon } from '../../ui/PriorityIcon'
import { useShortcuts } from '../../ui/shortcuts'
import { StatusIcon } from '../../ui/StatusIcon'
import { useCappedField } from '../../ui/useCappedField'
import { useKbContext } from '../kb/context'
import { useProjectByKey } from './hooks'
import { ProjectTile } from './ProjectTile'
import { peekReturnFocus, saveListScroll, setReturnFocus, takeListScroll, takeReturnFocus } from './route'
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
  // Read-only: no quick add and no status menus (FR-10).
  const canEdit = useCan(orgId, { workspaceId: project.workspaceId, projectId: project.id })
  const heading = useRef<HTMLHeadingElement>(null)
  const quickAdd = useRef<HTMLInputElement>(null)
  const pendingStep = useRef<{ origin: HTMLElement; delta: number } | null>(null)
  const waitingForReturnFocus = useRef(false)
  const [errors, setErrors] = useState<Record<string, string>>({})
  useHeadingFocus(heading)
  // ↑ ↓ and J K move between the issues; Enter opens the one marked (it is a link).
  // False where there is nowhere to go, so the key stays the page's (an arrow still scrolls).
  const step = (delta: number) => () => {
    const rows = [...document.querySelectorAll('[data-testid="issue-list"] .issue-row')]
    const links = rows.map((r) => r.querySelector<HTMLElement>('a.issue-row-main'))
    // From the row that holds focus, whatever in it does (a status button, Retry); with none, the first.
    const here = document.activeElement?.closest('.issue-row')
    const at = here ? rows.indexOf(here) : -1
    if (delta < 0 && at === 0) return false
    // A row not yet saved has no link: it is passed over.
    const ahead = at < 0 ? links : delta > 0 ? links.slice(at + 1) : links.slice(0, at).reverse()
    const next = ahead.find((link) => !!link)
    if (query.data?.nextCursor && here && (!next || next.closest('.issue-group') !== here.closest('.issue-group'))) {
      pendingStep.current = { origin: here as HTMLElement, delta }
      if (!query.data.loadError && !query.data.loadingMore && !query.isFetching) void issues.loadMore(orgId, project.id)
      return
    }
    if (!next) return false
    next.focus()
  }
  // Continue a requested movement after enough pages have arrived to know the
  // next row in grouped order. Leave it pending across a failed load for Retry.
  useLayoutEffect(() => {
    const pending = pendingStep.current
    const origin = pending?.origin
    if (!origin || !origin.isConnected) { pendingStep.current = null; return }
    const active = document.activeElement
    if (active && active !== document.body && !origin.contains(active) && !(active as HTMLElement).matches('[data-retry-issues]')) {
      pendingStep.current = null
      return
    }
    const rows = [...document.querySelectorAll('[data-testid="issue-list"] .issue-row')]
    const at = rows.indexOf(origin)
    const candidates = pending.delta > 0 ? rows.slice(at + 1) : rows.slice(0, at).reverse()
    const next = candidates.map((r) => r.querySelector<HTMLElement>('a.issue-row-main')).find(Boolean)
    if (query.data?.nextCursor && (!next || next.closest('.issue-group') !== origin.closest('.issue-group'))) {
      if (!query.data.loadError && !query.data.loadingMore && !query.isFetching) void issues.loadMore(orgId, project.id)
      return
    }
    pendingStep.current = null
    next?.focus()
  }, [model, query.data, query.isFetching, issues, orgId, project.id])

  // The arrows move it only from the page itself; elsewhere (the rail) they are not the list's.
  const arrow = (delta: number) => () => {
    const on = document.activeElement
    return !on || on === document.body || on.closest('#content') ? step(delta)() : false
  }
  useShortcuts({ c: () => quickAdd.current?.focus(), j: step(1), k: step(-1), ArrowDown: arrow(1), ArrowUp: arrow(-1) })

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
    const moved = () => {
      if (!waitingForReturnFocus.current) return
      waitingForReturnFocus.current = false
      takeReturnFocus()
    }
    document.addEventListener('focusin', moved)
    return () => document.removeEventListener('focusin', moved)
  }, [])
  useLayoutEffect(() => {
    if (!ready) return
    const pendingId = peekReturnFocus()
    const pendingRow = pendingId ? document.querySelector<HTMLElement>(`[data-issue-id="${pendingId}"] .issue-row-main`) : null
    if (pendingId && !pendingRow && (query.data?.loaded === false || query.data?.nextCursor)) {
      waitingForReturnFocus.current = true
      if (query.data.nextCursor && !query.isFetching && !query.data.loadingMore && !query.data.loadError) void issues.loadMore(orgId, project.id)
      return
    }
    waitingForReturnFocus.current = false
    const top = takeListScroll(project.keyPrefix)
    const box = document.getElementById('content')
    if (box && top !== undefined) box.scrollTop = top
    const id = takeReturnFocus()
    const row = id ? document.querySelector<HTMLElement>(`[data-issue-id="${id}"] .issue-row-main`) : null
    if (!row) return
    // Marked however the person came back, until focus moves on (ui/FocusDot).
    row.setAttribute('data-focus-mark', '')
    const moved = () => {
      // Switching window blurs it too, with focus still here.
      if (document.activeElement === row) return
      row.removeAttribute('data-focus-mark')
      row.removeEventListener('blur', moved)
    }
    row.addEventListener('blur', moved)
    row.focus({ preventScroll: true })
  }, [ready, project.id, project.keyPrefix, model, query.data, query.isFetching, issues, orgId])

  const p = row ?? project
  if (query.isError && !query.data) {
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
          <code>{p.keyPrefix}</code> · {issues.openCount(orgId, p.id)} {issues.listIncomplete(orgId, p.id) ? 'loaded open' : 'open'}
        </p>
        <h1 className="project-title" id="project-title" ref={heading} tabIndex={-1}>
          {p.name}
        </h1>
      </header>
      {canEdit && <QuickAdd ref={quickAdd} project={p} />}
      {!model ? (
        <BrandedLoader />
      ) : (
        <div className="issue-groups" data-testid="issue-list">
          {model.groups.map((g) => (
            <section key={g.status.id} className="issue-group" data-empty={g.issues.length ? undefined : ''} aria-labelledby={`group-${g.status.id}`}>
              <h2 className="group-head" id={`group-${g.status.id}`}>
                <StatusIcon category={g.status.category} label={null} />
                <span className="group-name">{g.status.name}</span>
                <span className="group-count">{g.issues.length}{issues.listIncomplete(orgId, p.id) ? ' loaded' : ''}</span>
              </h2>
              {g.issues.length > 0 && (
                <ul className="issue-rows">
                  {g.issues.map((i) => (
                    <IssueListRow key={i.id} issue={i} project={p} canEdit={canEdit} error={errors[i.id]} onStatus={() => setErrors((m) => without(m, i.id))} />
                  ))}
                </ul>
              )}
            </section>
          ))}
        </div>
      )}
      {query.isError && query.data && (
        <div className="row-note" role="status">Couldn’t refresh issues. <button type="button" className="tree-note-btn" onClick={() => void query.refetch()}>Retry</button></div>
      )}
      {query.data?.nextCursor && (
        <div className="row-note" role="status">
          {query.data.loadError && <span>{query.data.loadError} </span>}
          <button type="button" data-retry-issues className="tree-note-btn" disabled={query.data.loadingMore || query.isFetching} onClick={() => void issues.loadMore(orgId, project.id)}>
            {query.data.loadingMore || query.isFetching ? 'Loading more…' : query.data.loadError ? 'Retry loading more' : 'Load more issues'}
          </button>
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
    <form noValidate className="quick-add" onSubmit={submit} data-testid="quick-add-form">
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

function IssueListRow({ issue, project, canEdit, error, onStatus }: { issue: IssueRow; project: ProjectRow; canEdit: boolean; error?: string; onStatus: () => void }) {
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
      {/* The slot stays for No priority, so the type labels line up. */}
      <span className="issue-priority">
        {issue.priority !== 'none' && <PriorityIcon priority={issue.priority} label={`Priority: ${PRIORITY_NAME[issue.priority]}`} />}
      </span>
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
        {status && !canEdit && (
          <span className="status-btn" data-testid="status-readonly" role="img" aria-label={`Status: ${status.name}`}>
            <StatusIcon category={status.category} label={null} />
          </span>
        )}
        {status && canEdit && project.statuses && (
          <StatusMenu
            triggerProps={{ className: 'status-btn', 'data-celebrate': celebrate ? '' : undefined, 'aria-label': `Status: ${status.name}, change status`, 'data-testid': 'status-button' }}
            statuses={project.statuses}
            current={issue.statusId}
            onChoose={(s) => {
              onStatus()
              changeStatus(issues, orgId, issue, project, s)
            }}
          >
            <StatusIcon category={status.category} label={null} />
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
