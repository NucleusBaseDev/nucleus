import { Link } from '@tanstack/react-router'
import { useEffect, useId, useRef, useState, type FormEvent } from 'react'
import { atLeast, roleFor, useAccess, useCan } from '../../data/access'
import { titleProblem, type IssueRow, type ProjectRow } from '../../data/issues'
import { useIssues, useIssuesVersion, useOrgProjects, useProjectCatalogs } from '../../data/issuesHooks'
import { useSession } from '../../data/queries'
import type { StatusJSON } from '../../data/client'
import { Button } from '../../ui/Button'
import { useCommands } from '../../ui/commands/registry'
import { localToday } from '../../ui/dates'
import { DateText } from '../../ui/DateText'
import { GroupHeader } from '../../ui/GroupHeader'
import { IssueLine } from '../../ui/IssueLine'
import { ProjectTile } from '../../ui/ProjectTile'
import { issueParts, lastProject, movedTo } from '../issues'
import { useOfferUndo } from '../undo'
import { useKbContext } from '../../data/kbContext'
import { ProjectPicker } from './ProjectPicker'
import { openToday } from '../../data/today'
import { onToday, useTodayQuery } from './todayData'
import { ScreenHeader } from '../../ui/ScreenHeader'
import { useScreenTitle } from '../../ui/screenTitle'
import addField from '../../ui/addField.module.css'
import rowList from '../../ui/rows.module.css'
import rowNote from '../../ui/rowNote.module.css'
import srOnly from '../../ui/srOnly.module.css'
import { Switch } from '../../ui/Switch'
import styles from './TodayScreen.module.css'

type Row = { workspace: { id: string; name: string }; project: ProjectRow; statuses: StatusJSON[]; issue: IssueRow }

export function TodayEntry() {
  const { ws } = useKbContext()
  return <TodayScreen key={ws.id} />
}

export function TodayScreen() {
  const { orgId, org, ws, todayAll: all = false, setTodayAll } = useKbContext()
  const issues = useIssues()
  const offerUndo = useOfferUndo()
  useIssuesVersion()
  const [collapsed, setCollapsed] = useState<string[]>([])
  const [title, setTitle] = useState('')
  const [projectId, setProjectId] = useState('')
  const [pickerOpen, setPickerOpen] = useState(false)
  const [focusWorkspace, setFocusWorkspace] = useState(ws.id)
  const [errors, setErrors] = useState<Record<string, string>>({})
  const input = useRef<HTMLInputElement>(null)
  const projectDescription = useId()
  useScreenTitle('Today')
  useCommands({ 'list.add': () => { input.current?.focus(); return !!input.current } })
  useEffect(() => issues.onEvent((e) => {
    if (e.orgId === orgId && e.kind === 'rejected' && !e.create) setErrors((prev) => ({ ...prev, [e.id]: `Couldn’t change ${e.title || 'the issue'}. ${e.message}` }))
  }), [issues, orgId])
  const scope = all ? '' : ws.id
  const query = useTodayQuery(orgId, scope, issues)
  useEffect(() => { void openToday(orgId, scope) }, [orgId, scope])
  const refresh = query.refetch
  // The server names the day; until it answers, due dates are written against the viewer's own.
  const today = query.data?.today ?? localToday()
  useEffect(() => {
    const onFocus = () => { void refresh() }
    window.addEventListener('focus', onFocus)
    return () => window.removeEventListener('focus', onFocus)
  }, [refresh])
  const { projects, pending: projectsPending } = useOrgProjects(orgId, org.workspaces)
  const user = useSession().data?.user
  const access = useAccess(orgId)
  const choices = projects.filter((p) => (all || p.workspaceId === ws.id) && !user?.root && !!access.data && atLeast(roleFor(access.data, { workspaceId: p.workspaceId, projectId: p.id }), 'editor'))
  const defaultWorkspace = all ? focusWorkspace : ws.id
  const preferred = lastProject(orgId, defaultWorkspace)
  const defaultProject = choices.find((p) => p.id === preferred) ?? choices.find((p) => p.workspaceId === defaultWorkspace) ?? choices[0]
  const selected = choices.some((p) => p.id === projectId) ? projectId : defaultProject?.id ?? ''
  const selectedProject = choices.find((p) => p.id === selected)
  // Whether there is a project to add to isn't known yet: the field keeps its place, so nothing below it moves.
  const undecided = !selectedProject && (projectsPending || access.isPending)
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
    if (!onToday(issue, statuses, user?.id, query.data?.today)) continue
    let byProject = groups.get(workspace.id)
    if (!byProject) { byProject = new Map(); groups.set(workspace.id, byProject) }
    const group = byProject.get(project.id) ?? []
    group.push(row); byProject.set(project.id, group)
  }
  for (const byProject of groups.values()) for (const group of byProject.values()) group.sort((a, b) => (a.issue.dueDate ?? '').localeCompare(b.issue.dueDate ?? '') || a.issue.id.localeCompare(b.issue.id))
  // Today's own answer has the statuses, without the types and labels.
  useProjectCatalogs(orgId, [...groups.values()].flatMap((byProject) => [...byProject.keys()]))
  const count = [...groups.values()].reduce((n, g) => n + [...g.values()].reduce((sum, rows) => sum + rows.length, 0), 0)
  const unknownProjects = issues.pendingToday(orgId).filter((entry) =>
    (all || entry.meta?.todayWorkspaceId === ws.id) && !rows.has(entry.target) && !projects.some((p) => p.id === entry.payload.projectId),
  )
  return <section className={styles.today} data-testid="today">
    <span className={styles.watermark} data-testid="today-watermark" aria-hidden="true" />
    <ScreenHeader title="Today" summary={query.data?.today && <DateText date={query.data.today} heading note={query.data.utcFallback ? '(UTC)' : undefined} tabStop />} summaryTestId="today-date" focus="once">
      <Switch checked={all} aria-label="All workspaces" onChange={(on) => setTodayAll?.(on)}>All<span className={styles.scopeRest}> workspaces</span></Switch>
      {(choices.length > 0 || undecided) && <Button kind="main" className={styles.newIssue} onClick={() => input.current?.focus()}>New issue</Button>}
    </ScreenHeader>
    {undecided && <div className={styles.addPlace} />}
    {selectedProject && <form className={`${styles.add} ${addField.field}`} data-focus-ring="within" onSubmit={create} onBlur={(e) => { if (!pickerOpen && !e.currentTarget.contains(e.relatedTarget as Node | null)) setProjectId('') }}>
      <span aria-hidden="true" className={styles.plus}>+</span>
      <input ref={input} data-focus-ring="none" aria-label="New issue title, due today" aria-describedby={projectDescription} value={title} onChange={(e) => setTitle(e.target.value)} onKeyDown={(e) => { if (e.key === 'Escape') e.currentTarget.blur() }} placeholder="Add an issue for today" />
      <span id={projectDescription} className={srOnly.srOnly}>in {selectedProject.name}</span>
      <ProjectPicker orgId={orgId} projects={choices} workspaces={org.workspaces} selected={selectedProject} open={pickerOpen} onOpenChange={setPickerOpen} onChoose={setProjectId} onLeave={() => setProjectId('')} titleRef={input} />
      <span className={styles.dueChip}>due today</span><Button type="submit" kind="main" onPointerDown={(e) => e.preventDefault()} unavailable={problem ? 'Not possible now: the reason is below.' : !query.data ? 'Today’s issues aren’t loaded.' : title.trim() ? undefined : 'Type a title first.'}>Add issue</Button>
    </form>}
    {problem && <p role="alert">{problem}</p>}
    {query.isPending && <p>Loading today’s issues…</p>}
    {query.isError && <p role="alert">Could not load today’s issues. <Button kind="quiet" size="small" onClick={() => void query.refetch()}>Try again</Button></p>}
    {query.data && !count && !unknownProjects.length && <div className={styles.clear}><h2>All clear.</h2><p>Nothing due today, nothing overdue. Your work is where it belongs.</p></div>}
    {unknownProjects.length > 0 && <section className={styles.group} aria-label="Pending issues with unavailable projects">
      <h2 className={styles.workspace}>Pending issues · project unavailable</h2>
      <ul className={rowList.rows}>{unknownProjects.map((entry) => <li key={entry.commandId} className={rowList.row} data-testid="today-row">
        <IssueLine issueKey={null} title={String(entry.payload.title)} due={entry.meta?.todayDate ? { date: entry.meta.todayDate, late: entry.meta.todayDate < today, today } : null} pending={entry.state !== 'failed'} failed={entry.state === 'failed'} phone="wrapped" />
        {entry.state === 'failed' && <p className={`${rowNote.note} ${rowNote.error}`} role="alert">Couldn’t save {String(entry.payload.title)}. <Button kind="quiet" size="small" onClick={() => issues.retry(entry.commandId)}>Retry</Button> <Button kind="quiet" size="small" onClick={() => issues.discard(entry.commandId)}>Discard</Button></p>}
      </li>)}</ul>
    </section>}
    {[...groups.entries()].map(([workspaceId, byProject]) => <div key={workspaceId} onFocusCapture={() => { if (all) setFocusWorkspace(workspaceId) }}>
      {all && <h2 className={styles.workspace}>{org.workspaces.find((w) => w.id === workspaceId)?.name} <span>{[...byProject.values()].reduce((n, g) => n + g.length, 0)}</span></h2>}
      {[...byProject.values()].map((items) => {
        const { project } = items[0]
        const open = !collapsed.includes(project.id)
        const overdue = items.filter(({ issue }) => !!issue.dueDate && issue.dueDate < today).length
        const toggle = (next: boolean) => setCollapsed(next ? collapsed.filter((id) => id !== project.id) : [...collapsed, project.id])
        return <section key={project.id} className={styles.group}>
          <GroupHeader level={all ? 3 : 2} icon={<ProjectTile projectId={project.id} size={18} />} name={project.name} code={project.keyPrefix} count={items.length} note={`${overdue} overdue`} open={open} onToggle={toggle} />
          {open && <ul className={rowList.rows}>{items.map((item) => <TodayRow key={item.issue.id} item={item} orgId={orgId} today={today} error={errors[item.issue.id]} onChange={(statusId) => {
            setErrors((prev) => ({ ...prev, [item.issue.id]: '' }))
            const to = item.statuses.find((s) => s.id === statusId)
            offerUndo(() => issues.setStatus(orgId, item.issue.id, statusId), movedTo(item.issue, to?.name ?? ''))
          }} />)}</ul>}
        </section>
      })}
    </div>)}
    {!!query.data?.doneToday && <p className={styles.done}>✓ {query.data.doneToday} done today</p>}
  </section>
}

/** An issue of Today: the shared row, and why it or its last change wasn't saved. */
function TodayRow({ item, orgId, today, error, onChange }: { item: Row; orgId: string; today: string; error?: string; onChange: (id: string) => void }) {
  const { issue, statuses, project } = item
  const issues = useIssues()
  const user = useSession().data?.user
  const canEdit = useCan(orgId, { workspaceId: project.workspaceId, projectId: project.id })
  const failed = issue.failed ? issues.failedFor(issue.id) : undefined
  const confirmed = !!issue.key && !issue.pending && !issue.failed
  const parts = issueParts(issue, project, today)
  return <li className={rowList.row} data-testid="today-row" data-issue-id={issue.id} data-overdue={parts.due?.late || undefined} data-pending={issue.pending || undefined}>
    <IssueLine
      issueKey={issue.key}
      prefix={project.keyPrefix}
      title={issue.title}
      status={statuses.find((s) => s.id === issue.statusId)}
      statuses={statuses}
      onStatus={canEdit && confirmed ? (s) => onChange(s.id) : undefined}
      {...parts}
      // Every row here is the user's own.
      assignee={user ? { id: user.id, name: user.username } : null}
      pending={!!issue.pending}
      failed={!!issue.failed}
      phone="wrapped"
      open={confirmed ? (main) => <Link {...main} to="/o/$orgId/issue/$issueKey" params={{ orgId, issueKey: issue.key! }} /> : undefined}
    />
    {failed && <p className={`${rowNote.note} ${rowNote.error}`} role="alert">Couldn’t save {issue.title}. <Button kind="quiet" size="small" onClick={() => issues.retry(failed.commandId)}>Retry</Button> <Button kind="quiet" size="small" onClick={() => issues.discard(failed.commandId)}>Discard</Button></p>}
    {error && <p className={`${rowNote.note} ${rowNote.error}`} role="alert">{error}</p>}
  </li>
}
