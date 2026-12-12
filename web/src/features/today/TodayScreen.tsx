import { useQuery } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import { useEffect, useId, useRef, useState, type FormEvent } from 'react'
import { atLeast, roleFor, useAccess, useCan } from '../../data/access'
import { titleProblem, type IssueRow, type ProjectRow } from '../../data/issues'
import { useIssues, useIssuesVersion, useOrgProjects } from '../../data/issuesHooks'
import { useSession } from '../../data/queries'
import { getToday, type TodayPage } from '../../data/today'
import type { StatusJSON } from '../../data/client'
import { PRIORITY_NAME } from '../../data/client'
import { useInitialHeadingFocus } from '../../ui/focus'
import { useCommands } from '../../ui/commands/registry'
import { StatusIcon } from '../../ui/StatusIcon'
import { StatusMenu } from '../issues/StatusMenu'
import { lastProject } from '../issues/route'
import { useKbContext } from '../kb/context'
import { ProjectPicker } from './ProjectPicker'
import './today.css'

type Row = { workspace: { id: string; name: string }; project: ProjectRow; statuses: StatusJSON[]; issue: IssueRow }

export function TodayEntry() {
  const { ws } = useKbContext()
  return <TodayScreen key={ws.id} />
}

export function TodayScreen() {
  const { orgId, org, ws } = useKbContext()
  const issues = useIssues()
  useIssuesVersion()
  const [all, setAll] = useState(false)
  const [collapsed, setCollapsed] = useState<string[]>([])
  const [title, setTitle] = useState('')
  const [projectId, setProjectId] = useState('')
  const [pickerOpen, setPickerOpen] = useState(false)
  const [focusWorkspace, setFocusWorkspace] = useState(ws.id)
  const [errors, setErrors] = useState<Record<string, string>>({})
  const heading = useRef<HTMLHeadingElement>(null)
  const input = useRef<HTMLInputElement>(null)
  const projectDescription = useId()
  useInitialHeadingFocus(heading)
  useCommands({ 'list.add': () => { input.current?.focus(); return !!input.current } })
  useEffect(() => issues.onEvent((e) => {
    if (e.orgId === orgId && e.kind === 'rejected' && !e.create) setErrors((prev) => ({ ...prev, [e.id]: `Couldn’t change ${e.title || 'the issue'}. ${e.message}` }))
  }), [issues, orgId])
  const query = useQuery<TodayPage>({
    queryKey: ['today', orgId, all ? '' : ws.id],
    // Ask the server for its calendar date; the browser's zone may differ.
    refetchInterval: (q) => Math.max(1, Math.min(60_000, q.state.data?.rolloverInMs ?? 60_000)),
    refetchOnWindowFocus: 'always',
    queryFn: async ({ signal }) => {
      const result = await getToday(orgId, all ? '' : ws.id, signal)
      issues.applyToday(orgId, result.items)
      return result
    },
  })
  const refresh = query.refetch
  useEffect(() => {
    const onFocus = () => { void refresh() }
    window.addEventListener('focus', onFocus)
    return () => window.removeEventListener('focus', onFocus)
  }, [refresh])
  const { projects } = useOrgProjects(orgId, org.workspaces)
  const user = useSession().data?.user
  const access = useAccess(orgId)
  const choices = projects.filter((p) => (all || p.workspaceId === ws.id) && !user?.root && !!access.data && atLeast(roleFor(access.data, { workspaceId: p.workspaceId, projectId: p.id }), 'editor'))
  const defaultWorkspace = all ? focusWorkspace : ws.id
  const preferred = lastProject(orgId, defaultWorkspace)
  const defaultProject = choices.find((p) => p.id === preferred) ?? choices.find((p) => p.workspaceId === defaultWorkspace) ?? choices[0]
  const selected = choices.some((p) => p.id === projectId) ? projectId : defaultProject?.id ?? ''
  const selectedProject = choices.find((p) => p.id === selected)
  const problem = title.trim() ? titleProblem(title) : null
  const create = (e: FormEvent) => {
    e.preventDefault()
    if (!title.trim() || problem || !selectedProject || !query.data?.today) return
    issues.createIssue(orgId, selectedProject.id, title, undefined, query.data.today, selectedProject.workspaceId)
    setTitle('')
    input.current?.focus()
  }
  // Server rows and the queue share entity keys. Pending creates come from the
  // project list, so they survive a refetch, retry and reload of the outbox.
  const rows = new Map<string, Row>()
  for (const item of query.data?.items ?? []) {
    const row = issues.issue(orgId, item.issue.id) ?? item.issue
    rows.set(row.id, { ...item, project: issues.project(orgId, item.project.id) ?? item.project, issue: row })
  }
  for (const project of projects) {
    if (!all && project.workspaceId !== ws.id) continue
    const workspace = org.workspaces.find((w) => w.id === project.workspaceId)
    if (!workspace) continue
    for (const id of issues.listIds(orgId, project.id) ?? []) {
      const issue = issues.issue(orgId, id)
      if (issue && (issue.pending || issue.failed) && issue.assigneeId === user?.id && issue.dueDate && (!query.data?.today || issue.dueDate <= query.data.today)) {
        rows.set(id, { workspace, project, statuses: project.statuses ?? [], issue })
      }
    }
  }
  const groups = new Map<string, Map<string, Row[]>>()
  for (const row of rows.values()) {
    const { issue, statuses, project, workspace } = row
    const current = statuses.find((s) => s.id === issue.statusId)
    if (current?.category === 'done' || issue.assigneeId !== user?.id || !issue.dueDate || (query.data?.today && issue.dueDate > query.data.today)) continue
    let byProject = groups.get(workspace.id)
    if (!byProject) { byProject = new Map(); groups.set(workspace.id, byProject) }
    const group = byProject.get(project.id) ?? []
    group.push(row); byProject.set(project.id, group)
  }
  for (const byProject of groups.values()) for (const group of byProject.values()) group.sort((a, b) => (a.issue.dueDate ?? '').localeCompare(b.issue.dueDate ?? '') || a.issue.id.localeCompare(b.issue.id))
  const count = [...groups.values()].reduce((n, g) => n + [...g.values()].reduce((sum, rows) => sum + rows.length, 0), 0)
  const unknownProjects = issues.pendingToday(orgId).filter((entry) =>
    (all || entry.meta?.todayWorkspaceId === ws.id) && !rows.has(entry.target) && !projects.some((p) => p.id === entry.payload.projectId),
  )
  return <section className="today" data-testid="today">
    <span className="today-watermark" aria-hidden="true">NUCLEUS</span>
    <header className="today-head">
      <div><p className="today-eyebrow">{query.data?.today}{query.data?.utcFallback ? ' (UTC)' : ''} · {all ? 'All workspaces' : ws.name}</p>
        <h1 ref={heading} tabIndex={-1}>Today</h1><p className="today-subtitle">Your work, ready for today.</p></div>
      <div className="today-head-actions"><label className="today-scope"><input type="checkbox" checked={all} onChange={(e) => setAll(e.target.checked)} /> All workspaces</label>
        {choices.length > 0 && <button type="button" className="btn-primary" onClick={() => input.current?.focus()}>New issue</button>}</div>
    </header>
    {selectedProject && <form className="today-add quick-add" onSubmit={create} onBlur={(e) => { if (!pickerOpen && !e.currentTarget.contains(e.relatedTarget as Node | null)) setProjectId('') }}>
      <span aria-hidden="true" className="today-plus">+</span>
      <input ref={input} aria-label="New issue title, due today" aria-describedby={projectDescription} value={title} onChange={(e) => setTitle(e.target.value)} onKeyDown={(e) => { if (e.key === 'Escape') e.currentTarget.blur() }} placeholder="Add an issue for today" />
      <span id={projectDescription} className="sr-only">in {selectedProject.name}</span>
      <ProjectPicker orgId={orgId} projects={choices} workspaces={org.workspaces} selected={selectedProject} open={pickerOpen} onOpenChange={setPickerOpen} onChoose={setProjectId} onLeave={() => setProjectId('')} titleRef={input} />
      <span className="today-due-chip">due today</span><button type="submit" className="btn-primary" onPointerDown={(e) => e.preventDefault()} disabled={!query.data || !!problem || !title.trim()}>Add issue</button>
    </form>}
    {problem && <p role="alert">{problem}</p>}
    {query.isPending && <p>Loading today’s issues…</p>}
    {query.isError && <p role="alert">Could not load today’s issues. <button onClick={() => void query.refetch()}>Try again</button></p>}
    {query.data && !count && !unknownProjects.length && <div className="today-empty"><h2>All clear.</h2><p>Nothing due today, nothing overdue. Your work is where it belongs.</p></div>}
    {unknownProjects.length > 0 && <section className="today-group" aria-label="Pending issues with unavailable projects">
      <h2 className="today-workspace">Pending issues · project unavailable</h2>
      {unknownProjects.map((entry) => <div key={entry.commandId} className="today-row-wrap" data-testid="today-row">
        <div className="today-row"><span className="today-pending-title">{String(entry.payload.title)}</span>{entry.meta?.todayDate && <time dateTime={entry.meta.todayDate}>{entry.meta.todayDate}</time>}</div>
        {entry.state === 'failed' && <p className="row-note row-failed" role="alert">Couldn’t save {String(entry.payload.title)}. <button type="button" className="tree-note-btn" onClick={() => issues.retry(entry.commandId)}>Retry</button> <button type="button" className="tree-note-btn" onClick={() => issues.discard(entry.commandId)}>Discard</button></p>}
      </div>)}
    </section>}
    {[...groups.entries()].map(([workspaceId, byProject]) => <div key={workspaceId} className="today-workspace-group" onFocusCapture={() => { if (all) setFocusWorkspace(workspaceId) }}>
      {all && <h2 className="today-workspace">{org.workspaces.find((w) => w.id === workspaceId)?.name} <span>{[...byProject.values()].reduce((n, g) => n + g.length, 0)}</span></h2>}
      {[...byProject.values()].map((items) => {
        const { project } = items[0]
        const open = !collapsed.includes(project.id)
        const overdue = items.filter(({ issue }) => !!issue.dueDate && issue.dueDate < (query.data?.today ?? '')).length
        const toggle = (next: boolean) => setCollapsed(next ? collapsed.filter((id) => id !== project.id) : [...collapsed, project.id])
        return <section key={project.id} className="today-group">
          <button className="today-group-heading" aria-expanded={open} onClick={() => toggle(!open)} onKeyDown={(e) => { if (e.key === 'ArrowLeft' && open) { e.preventDefault(); toggle(false) } else if (e.key === 'ArrowRight' && !open) { e.preventDefault(); toggle(true) } }}>
            <span>{open ? '▾' : '▸'} &nbsp; {project.name} <small>{project.keyPrefix} · {items.length}</small></span><small>{overdue} overdue</small>
          </button>
          {open && items.map((item) => <TodayRow key={item.issue.id} item={item} orgId={orgId} today={query.data?.today ?? ''} error={errors[item.issue.id]} onChange={(statusId) => {
            setErrors((prev) => ({ ...prev, [item.issue.id]: '' }))
            issues.setStatus(orgId, item.issue.id, statusId)
          }} />)}
        </section>
      })}
    </div>)}
    {!!query.data?.doneToday && <p className="today-done">✓ {query.data.doneToday} done today</p>}
  </section>
}

function TodayRow({ item, orgId, today, error, onChange }: { item: Row; orgId: string; today: string; error?: string; onChange: (id: string) => void }) {
  const { issue, statuses, project } = item
  const issues = useIssues()
  const canEdit = useCan(orgId, { workspaceId: project.workspaceId, projectId: project.id })
  const status = statuses.find((s) => s.id === issue.statusId)
  const failed = issue.failed ? issues.failedFor(issue.id) : undefined
  const overdue = !!today && !!issue.dueDate && issue.dueDate < today
  return <div className="today-row-wrap" data-testid="today-row" data-overdue={overdue || undefined} data-pending={issue.pending || undefined}>
    <div className="today-row">
      {status && (canEdit && issue.key && !issue.pending && !issue.failed ? <StatusMenu statuses={statuses} current={issue.statusId} triggerProps={{ className: 'status-btn', 'aria-label': `Status: ${status.name}, change status` }} onChoose={(s) => onChange(s.id)}><StatusIcon category={status.category} label={null} /></StatusMenu> : <StatusIcon category={status.category} label={status.name} />)}
      <span className="today-key">{issue.key ?? `${project.keyPrefix}-…`}</span>
      {issue.key && !issue.pending && !issue.failed ? <Link to="/o/$orgId/issue/$issueKey" params={{ orgId, issueKey: issue.key }}>{issue.title}</Link> : <span className="today-pending-title">{issue.title}</span>}
      {issue.pending && <span>Saving…</span>}
      {status && <span className="today-status">{status.name}</span>}
      {issue.priority !== 'none' && <span>{PRIORITY_NAME[issue.priority]}</span>}
      {issue.dueDate && <time dateTime={issue.dueDate}>{!today ? issue.dueDate : overdue ? `Overdue · ${issue.dueDate}` : 'Today'}</time>}
    </div>
    {failed && <p className="row-note row-failed" role="alert">Couldn’t save {issue.title}. <button type="button" className="tree-note-btn" onClick={() => issues.retry(failed.commandId)}>Retry</button> <button type="button" className="tree-note-btn" onClick={() => issues.discard(failed.commandId)}>Discard</button></p>}
    {error && <p className="row-note row-error" role="alert">{error}</p>}
  </div>
}
