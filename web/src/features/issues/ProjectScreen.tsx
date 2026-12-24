import { Link, useNavigate } from '@tanstack/react-router'
import { useEffect, useLayoutEffect, useMemo, useRef, useState, type FormEvent, type RefObject } from 'react'
import { useCan } from '../../data/access'
import { ApiError, PRIORITIES, PRIORITY_NAME, type Priority } from '../../data/client'
import { titleProblem, type IssueRow, type ProjectRow } from '../../data/issues'
import { nestedUnder, nestRows, openRows, type NestedRow } from '../../data/issueNesting'
import { useIssueList, useIssues, useIssuesVersion } from '../../data/issuesHooks'
import { clearFilters, hasFilters, searchOfView, viewFromSearch, type ListGroup, type ListView, type ViewSearch } from '../../data/issueView'
import { announce } from '../../ui/announce'
import { BrandedLoader } from '../../ui/BrandedLoader'
import { useHeadingFocus } from '../../ui/focus'
import { useSingleKeysOn } from '../../data/preferences'
import { useSession } from '../../data/queries'
import { ChevronRightIcon, PlusIcon } from '../../ui/icons'
import { PriorityIcon } from '../../ui/PriorityIcon'
import { useCommands } from '../../ui/commands/registry'
import { StatusIcon } from '../../ui/StatusIcon'
import { useCappedField } from '../../ui/useCappedField'
import { useKbContext } from '../../data/kbContext'
import { FilterPicker, type FilterOption } from './FilterPicker'
import { useProjectByKey } from './hooks'
import { assigneeName, assigneeOptions, issueLabels, labelOptions, overdue } from './attributes'
import { Avatar, DueText, LabelChip } from './IssueAtoms'
import { ProjectTile } from './ProjectTile'
import { BoardView } from './BoardView'
import { FilterBar } from './FilterBar'
import { GroupMark } from './GroupMark'
import { KeepRowFocus } from './KeepRowFocus'
import { HiddenCount, NestedItem, ParentHint, SubIssuesToggle } from './RowNesting'
import { listMode, useGroupFolds, peekReturnFocus, useQuickAddRequest, rememberedView, rememberListMode, rememberView, saveListScroll, setReturnFocus, takeListScroll, takeReturnFocus, type ListMode } from './route'
import { changeStatus, useCelebrating } from './status'
import { StatusMenu } from './StatusMenu'
import { useNestFolds } from './useNestFolds'
import './issues.css'

/**
 * A project's issues as a list or a board (`mockups/key-board.html`; DESIGN
 * Board & list): filtered, sorted and grouped as the route's search params
 * say (FR-47), remembered per project with the list/board choice. The list
 * groups rows by the chosen field (empty groups collapse to one line) and
 * nests sub-issues under a parent in the same group; the
 * board shows one column per value. Quick-add at the top (`C` focuses it;
 * Enter creates and keeps focus for the next).
 */
export function ProjectScreen({ projectKey, search = {} }: { projectKey: string; search?: ViewSearch }) {
  const userId = useSession().data?.user?.id
  const { project, pending } = useProjectByKey(projectKey)
  if (!project) {
    if (pending) return <BrandedLoader />
    return (
      <div className="kb-state" data-testid="route">
        Not found or no access.
      </div>
    )
  }
  if (!userId) return <BrandedLoader />
  return <ProjectList key={`${userId}.${project.id}`} userId={userId} project={project} search={search} />
}

// The cards and rows J/K and the arrows step through, and their groups.
const ITEMS = '[data-view-items] .issue-row, [data-view-items] .board-card'
const OPENER = 'a.issue-row-main, a.board-card-main'
const GROUP = '.issue-group, .board-column'

function ProjectList({ userId, project, search }: { userId: string; project: ProjectRow; search: ViewSearch }) {
  const { orgId } = useKbContext()
  const issues = useIssues()
  const navigate = useNavigate()
  useIssuesVersion()
  const searchKey = JSON.stringify(search)
  // eslint-disable-next-line react-hooks/exhaustive-deps
  const asked = useMemo(() => viewFromSearch(search), [searchKey])
  const { query, model, project: row, view, counts } = useIssueList(orgId, project.id, asked)
  const [mode, setModeState] = useState<ListMode>(() => listMode(orgId, project.id))
  const { folded, setFolded } = useGroupFolds(userId, project.id, mode, view.group)
  const { closed, setClosed } = useNestFolds(userId, project.id)
  const allFolded = !!model?.groups.length && model.groups.every(folded)
  const setMode = (m: ListMode) => {
    setModeState(m)
    rememberListMode(orgId, project.id, m)
  }
  const setView = (next: ListView) => {
    const s = searchOfView(next)
    rememberView(orgId, project.id, s)
    void navigate({ to: '/o/$orgId/p/$projectKey', params: { orgId, projectKey: project.keyPrefix }, search: s, replace: true })
  }
  // Opened with no view in the address: the one last used on this project.
  useLayoutEffect(() => {
    if (Object.keys(search).length) return
    const r = rememberedView(orgId, project.id)
    if (Object.keys(r).length) void navigate({ to: '/o/$orgId/p/$projectKey', params: { orgId, projectKey: project.keyPrefix }, search: r, replace: true })
    // Only on arrival.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [project.id])
  const listView = useMemo(() => searchOfView(view), [view])
  // A view naming statuses, labels or people the project no longer has: the cleaned one replaces it, in the address and in memory.
  useEffect(() => {
    if (view !== asked && JSON.stringify(listView) !== searchKey) setView(view)
    // setView is remade each render; the view decides.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [view, asked, listView, searchKey])
  // Read-only: no quick add, no status menus, no drag (FR-10).
  const canEdit = useCan(orgId, { workspaceId: project.workspaceId, projectId: project.id })
  const heading = useRef<HTMLHeadingElement>(null)
  const quickAdd = useRef<HTMLInputElement>(null)
  const pendingStep = useRef<{ origin: HTMLElement; delta: number } | null>(null)
  const waitingForReturnFocus = useRef(false)
  const [errors, setErrors] = useState<Record<string, string>>({})
  // The picker A, L or P opened on the focused row.
  const [rowPicker, setRowPicker] = useState<{ id: string; which: RowPicker } | null>(null)
  useHeadingFocus(heading)
  useQuickAddRequest(project.id, () => {
    quickAdd.current?.focus()
    return !!quickAdd.current
  }, canEdit)
  const more = () => {
    if (query.data?.nextCursor && !query.data.loadError && !query.data.loadingMore && !query.isFetching) void issues.loadMore(orgId, project.id, view)
  }
  // ↑ ↓ and J K move between the issues; Enter opens the one marked (it is a link).
  // False where there is nowhere to go, so the key stays the page's (an arrow still scrolls).
  const step = (delta: number) => () => {
    const rows = [...document.querySelectorAll(ITEMS)]
    const links = rows.map((r) => r.querySelector<HTMLElement>(OPENER))
    // From the row that holds focus, whatever in it does (a status button, Retry); with none, the first.
    const here = document.activeElement?.closest('.issue-row, .board-card')
    const at = here ? rows.indexOf(here) : -1
    if (delta < 0 && at === 0) return false
    // A row not yet saved has no link: it is passed over.
    const ahead = at < 0 ? links : delta > 0 ? links.slice(at + 1) : links.slice(0, at).reverse()
    const next = ahead.find((link) => !!link)
    if (query.data?.nextCursor && here && (!next || next.closest(GROUP) !== here.closest(GROUP))) {
      pendingStep.current = { origin: here as HTMLElement, delta }
      more()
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
    const rows = [...document.querySelectorAll(ITEMS)]
    const at = rows.indexOf(origin)
    const candidates = pending.delta > 0 ? rows.slice(at + 1) : rows.slice(0, at).reverse()
    const next = candidates.map((r) => r.querySelector<HTMLElement>(OPENER)).find(Boolean)
    if (query.data?.nextCursor && (!next || next.closest(GROUP) !== origin.closest(GROUP))) {
      if (query.data?.nextCursor && !query.data.loadError && !query.data.loadingMore && !query.isFetching) void issues.loadMore(orgId, project.id, view)
      return
    }
    pendingStep.current = null
    next?.focus()
  }, [model, query.data, query.isFetching, issues, orgId, project.id, view])

  // The arrows move it only from the page itself; elsewhere (the rail) they are not the list's.
  const arrow = (delta: number) => () => {
    const on = document.activeElement
    return !on || on === document.body || on.closest('#content') ? step(delta)() : false
  }
  // A, L and P on a focused row open its assignee, labels or priority picker.
  const pickOnRow = (which: RowPicker) => () => {
    const here = canEdit ? document.activeElement?.closest<HTMLElement>('[data-testid="issue-list"] .issue-row') : null
    const r = here?.dataset.issueId ? issues.issue(orgId, here.dataset.issueId) : undefined
    if (!r?.key || r.pending || r.failed) return false
    setRowPicker({ id: r.id, which })
  }
  // J and K move from anywhere; the arrows only from the page itself.
  const move = (delta: number) => (e?: KeyboardEvent) => (e?.key.startsWith('Arrow') ? arrow(delta)() : step(delta)())
  useCommands({
    'list.add': canEdit && (() => quickAdd.current?.focus()),
    'list.next': move(1),
    'list.prev': move(-1),
    'list.assignee': pickOnRow('assignee'),
    'list.labels': pickOnRow('labels'),
    'list.priority': pickOnRow('priority'),
  })

  // A refused change snaps back (the data layer) with its reason inline.
  useEffect(
    () =>
      issues.onEvent((e) => {
        if (e.kind === 'rejected' && !e.create && e.orgId === orgId) setErrors((m) => ({ ...m, [e.id]: `Couldn’t change ${e.title || 'the issue'}. ${e.message}` }))
      }),
    [issues, orgId],
  )

  // Back from an issue: the view's scroll and the originating row or card return.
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
    const opener = (id: string) => document.querySelector<HTMLElement>(`[data-issue-id="${id}"] .issue-row-main, [data-issue-id="${id}"] .board-card-main`)
    const pendingId = peekReturnFocus()
    const pendingRow = pendingId ? opener(pendingId) : null
    if (pendingId && !pendingRow) {
      const destination = model?.groups.find((group) => folded(group) && group.issues.some((issue) => issue.id === pendingId))
      if (destination) {
        setFolded([destination], false)
        return
      }
      const over = mode === 'list' ? model?.groups.flatMap((g) => g.issues.filter((i) => i.id === pendingId).flatMap((i) => nestedUnder(g.issues, i))).filter(closed) : undefined
      if (over?.length) {
        setClosed(over, false)
        return
      }
    }
    if (pendingId && !pendingRow && (query.data?.loaded === false || query.data?.nextCursor)) {
      waitingForReturnFocus.current = true
      if (query.data?.nextCursor && !query.data.loadError && !query.data.loadingMore && !query.isFetching) void issues.loadMore(orgId, project.id, view)
      return
    }
    waitingForReturnFocus.current = false
    const scroll = takeListScroll(project.keyPrefix)
    const box = document.getElementById('content')
    if (box && scroll) box.scrollTop = scroll.top
    const board = document.querySelector<HTMLElement>('[data-testid="board"] .board-columns')
    if (board && scroll) board.scrollLeft = scroll.left
    const id = takeReturnFocus()
    const row = id ? opener(id) : null
    if (!row) return
    document.documentElement.removeAttribute('data-navigation-focus')
    row.focus({ preventScroll: true })
  }, [ready, project.id, project.keyPrefix, model, query.data, query.isFetching, issues, orgId, view, folded, setFolded, mode, closed, setClosed])

  const p = row ?? project
  if (query.isError && !query.data) {
    const gone = query.error instanceof ApiError && query.error.code === 'not_found'
    return (
      <div className="kb-state" data-testid="route">
        {gone ? 'Not found or no access.' : 'This project could not be loaded.'}
      </div>
    )
  }
  const incomplete = !!query.data && (query.data.loaded === false || !!query.data.nextCursor)
  // A group's count: over the whole filtered list while pages are missing, else the rows shown.
  const countOf = (g: ListGroup) => (incomplete ? (counts?.has(g.value) ? String(counts.get(g.value)) : `${g.issues.length} loaded`) : String(g.issues.length))
  const empty = !!model && model.groups.every((g) => g.issues.length === 0) && hasFilters(view) && !incomplete
  const nested = mode === 'list' ? (model?.groups ?? []).map((g) => nestRows(g.issues)) : []
  const nesting = nested.some((rows) => rows.some((r) => r.depth > 0))
  const stacked = nested.some((rows) => rows.some((r) => !!r.issue.parentId))
  return (
    <section className="project" data-testid="project" data-mode={mode} aria-labelledby="project-title">
      <header className="project-head">
        <div className="project-heading-label">
          <p className="project-eyebrow">
            <ProjectTile projectId={p.id} size={18} />
            <code>{p.keyPrefix}</code> · {issues.openCount(orgId, p.id)} {issues.listIncomplete(orgId, p.id) ? 'loaded open' : 'open'}
          </p>
          <h1 className="project-title" id="project-title" ref={heading} tabIndex={-1}>
            {p.name}
          </h1>
        </div>
      </header>
      <FilterBar
        view={view}
        project={p}
        mode={mode}
        onView={setView}
        onMode={setMode}
        allFolded={allFolded}
        onToggleAll={model?.groups.length && !empty ? () => setFolded(model.groups, !allFolded) : undefined}
      />
      {canEdit && <QuickAdd ref={quickAdd} project={p} />}
      {empty && (
        <div className="filtered-empty" role="status" data-testid="filtered-empty">
          <p className="empty-state-title">No issues match these filters.</p>
          <button type="button" className="btn-ghost btn-small" onClick={() => setView(clearFilters(view))}>
            Clear filters
          </button>
        </div>
      )}
      {!model ? (
        <BrandedLoader />
      ) : mode === 'board' ? (
        <div data-view-items>
          <BoardView
            project={p}
            groups={model.groups}
            folded={folded}
            onToggle={(group) => setFolded([group], !folded(group))}
            field={view.group}
            manual={view.sort === 'manual'}
            canEdit={canEdit}
            countOf={countOf}
            errors={errors}
            onMoved={(id) => setErrors((m) => without(m, id))}
            listView={listView}
          />
        </div>
      ) : empty ? null : (
        <KeepRowFocus parentOf={(id) => issues.issue(orgId, id)?.parentId}>
          <div className="issue-groups" data-testid="issue-list" data-view-items>
            {model.groups.map((g, at) => {
              const id = `group-${g.value || 'none'}`
              const rows = (
                <ul className="issue-rows">
                  {openRows(nested[at], closed).map((r) => (
                    <IssueListRow
                      key={r.issue.id}
                      row={r}
                      nesting={nesting}
                      stacked={stacked}
                      onToggle={() => setClosed([r.issue.id], !r.hidden)}
                      project={p}
                      canEdit={canEdit}
                      error={errors[r.issue.id]}
                      onStatus={(statusId) => {
                        setErrors((m) => without(m, r.issue.id))
                        // Keep a moved row and its completion feedback in sight.
                        const target = model.groups.find((group) => group.status?.id === statusId)
                        if (target && folded(target)) setFolded([target], false)
                        const over = target ? nestedUnder(target.issues, r.issue).filter(closed) : []
                        if (over.length) setClosed(over, false)
                      }}
                      picker={rowPicker?.id === r.issue.id ? rowPicker.which : null}
                      closePicker={() => setRowPicker(null)}
                      listView={listView}
                    />
                  ))}
                </ul>
              )
              if (view.group === 'none') return <section key="all" className="issue-group" aria-label="Issues">{g.issues.length > 0 && rows}</section>
              return (
                <section key={id} className="issue-group" data-empty={g.issues.length ? undefined : ''} aria-labelledby={id}>
                  <h2 className="group-head" id={id}>
                    <button type="button" aria-expanded={!folded(g)} onClick={() => setFolded([g], !folded(g))}>
                      <ChevronRightIcon size={14} />
                      <GroupMark group={g} field={view.group} />
                      <span className="group-name">{g.name}</span>
                      <span className="group-count">{countOf(g)}</span>
                    </button>
                  </h2>
                  {!folded(g) && g.issues.length > 0 && rows}
                </section>
              )
            })}
          </div>
        </KeepRowFocus>
      )}
      {query.isError && query.data && (
        <div className="row-note" role="status">Couldn’t refresh issues. <button type="button" className="tree-note-btn" onClick={() => void query.refetch()}>Retry</button></div>
      )}
      {query.data?.nextCursor && (
        <div className="row-note" role="status">
          {query.data.loadError && <span>{query.data.loadError} </span>}
          <button type="button" data-retry-issues className="tree-note-btn" disabled={query.data.loadingMore || query.isFetching} onClick={() => void issues.loadMore(orgId, project.id, view)}>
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
  const singleKeys = useSingleKeysOn()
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
        aria-keyshortcuts={singleKeys ? 'C' : undefined}
        aria-describedby={message ? 'quick-add-error' : undefined}
        autoComplete="off"
        enterKeyHint="done"
        data-testid="quick-add"
      />
      <span className="quick-add-caps" aria-hidden="true">
        {singleKeys && <kbd>C</kbd>}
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

type RowPicker = 'assignee' | 'labels' | 'priority'

/** Priorities as the picker lists them: none first, then highest to lowest. */
const PRIORITY_MENU: Priority[] = ['none', ...PRIORITIES.slice(1).reverse()]

function IssueListRow({ row, nesting, stacked, onToggle, project, canEdit, error, onStatus, picker, closePicker, listView }: {
  row: NestedRow
  /** Whether any row of the list is nested: the arrows then have a column. */
  nesting: boolean
  /** Whether the list has sub-issues, nested or not: a phone then puts titles on their own line. */
  stacked: boolean
  onToggle: () => void
  project: ProjectRow
  canEdit: boolean
  error?: string
  onStatus: (statusId: string) => void
  picker: RowPicker | null
  closePicker: () => void
  listView: ViewSearch
}) {
  const { orgId } = useKbContext()
  const issues = useIssues()
  const { issue, hidden } = row
  const parentKey = issue.parentId ? issues.parentKey(orgId, issue) : undefined
  const celebrate = useCelebrating(issue.id)
  const assignee = assigneeName(issue, project)
  const labels = issueLabels(issue, project)
  const late = overdue(issue, project)
  const status = project.statuses?.find((s) => s.id === issue.statusId)
  const isDone = (i: IssueRow) => project.statuses?.find((s) => s.id === i.statusId)?.category === 'done'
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
      {parentKey && <ParentHint parentKey={parentKey} nested={row.depth > 0} />}
      <span className="issue-title">{issue.title}</span>
      {hidden && <HiddenCount done={hidden.filter((r) => isDone(r.issue)).length} all={hidden.length} />}
      {issue.pending && (
        <span className="issue-saving" aria-hidden="true">
          Saving<i />
        </span>
      )}
      {labels.length > 0 && (
        <span className="issue-labels">
          {labels.map((l) => (
            <LabelChip key={l.id} label={l} />
          ))}
        </span>
      )}
      {type && <span className="issue-type">{type.name}</span>}
      {issue.dueDate && (
        <span className="issue-due">
          <span className="sr-only">Due </span>
          <DueText date={issue.dueDate} late={late} />
        </span>
      )}
      {/* The slots stay for No priority and no assignee, so the columns line up. */}
      <span className="issue-priority">
        {issue.priority !== 'none' && <PriorityIcon priority={issue.priority} label={`Priority: ${PRIORITY_NAME[issue.priority]}`} />}
      </span>
      <span className="issue-assignee">
        {assignee && (
          <>
            <Avatar name={assignee} userId={issue.assigneeId ?? ''} />
            <span className="sr-only">Assigned to {assignee}</span>
          </>
        )}
      </span>
    </>
  )
  const pick = (value: string) => {
    if ((picker === 'assignee' && value === (issue.assigneeId ?? '')) || (picker === 'priority' && value === issue.priority)) return
    if (picker === 'assignee') {
      issues.setAssignee(orgId, issue.id, value)
      announce(value ? `Assigned to ${project.members?.find((m) => m.userId === value)?.username ?? ''}` : 'Unassigned')
    } else if (picker === 'labels') {
      const on = (issue.labelIds ?? []).includes(value)
      issues.changeLabels(orgId, issue.id, on ? [] : [value], on ? [value] : [])
      const name = project.labels?.find((l) => l.id === value)?.name ?? ''
      announce(on ? `Removed ${name}` : `Added ${name}`)
    } else if (picker === 'priority') {
      issues.setPriority(orgId, issue.id, value as Priority)
      announce(PRIORITY_NAME[value as Priority])
    }
  }
  const priorityOptions: FilterOption[] = PRIORITY_MENU.map((v) => ({ value: v, name: PRIORITY_NAME[v], icon: <PriorityIcon priority={v} label={null} /> }))
  const pickerSpec =
    picker === 'assignee'
      ? { label: 'Assignee', testId: 'assignee-picker', placeholder: 'Filter people', options: assigneeOptions(project), selected: [issue.assigneeId ?? ''], multiple: false }
      : picker === 'labels'
        ? { label: 'Labels', testId: 'labels-picker', placeholder: 'Filter labels', options: labelOptions(project), selected: labels.map((l) => l.id), multiple: true }
        : { label: 'Priority', testId: 'priority-picker', placeholder: 'Filter priorities', options: priorityOptions, selected: [issue.priority], multiple: false }
  const line = (
    <div className="issue-row-line">
      {nesting && <SubIssuesToggle name={row.below ? (issue.key ?? issue.title) : undefined} closed={!!hidden} onToggle={onToggle} />}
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
            onStatus(s.id)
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
          state={{ listView }}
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
  )
  return (
    <NestedItem
      row={row}
      nesting={nesting}
      stacked={stacked}
      data-issue-id={issue.id}
      data-pending={issue.pending ? '' : undefined}
      data-failed={issue.failed ? '' : undefined}
      data-category={status?.category}
      data-overdue={late ? '' : undefined}
      data-testid="issue-row"
    >
      <FilterPicker
        {...pickerSpec}
        open={!!picker}
        onOpenChange={(o) => {
          if (!o) closePicker()
        }}
        onChoose={pick}
        align="end"
        returnFocus={() => document.querySelector<HTMLElement>(`[data-issue-id="${issue.id}"] a.issue-row-main`)}
        anchor={line}
      />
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
    </NestedItem>
  )
}
