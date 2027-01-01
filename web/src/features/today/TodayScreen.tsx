import { Link } from '@tanstack/react-router'
import { useEffect, useId, useRef, useState, type FormEvent } from 'react'
import { atLeast, roleFor, useAccess, useCan } from '../../data/access'
import { titleProblem, type IssueRow, type ProjectRow } from '../../data/issues'
import { useIssues, useIssuesVersion, useOrgProjects } from '../../data/issuesHooks'
import { useSession } from '../../data/queries'
import type { StatusJSON } from '../../data/client'
import { PRIORITY_NAME } from '../../data/client'
import { Button } from '../../ui/Button'
import { useInitialHeadingFocus } from '../../ui/focus'
import { useCommands } from '../../ui/commands/registry'
import { localToday } from '../../ui/dates'
import { DateText } from '../../ui/DateText'
import { DueText } from '../../ui/DueText'
import { ChevronRightIcon } from '../../ui/icons'
import { PriorityIcon } from '../../ui/PriorityIcon'
import { ProjectTile } from '../../ui/ProjectTile'
import { StatusIcon } from '../../ui/StatusIcon'
import { StatusMenu } from '../../ui/StatusMenu'
import { lastProject, movedTo } from '../issues'
import { useOfferUndo } from '../undo'
import { useKbContext } from '../../data/kbContext'
import { ProjectPicker } from './ProjectPicker'
import { openToday } from '../../data/today'
import { onToday, useTodayQuery } from './todayData'
import { useScreenTitle } from '../../ui/screenTitle'
import statusStyles from '../../ui/StatusIcon.module.css'
import addField from '../../ui/addField.module.css'
import rowNote from '../../ui/rowNote.module.css'
import displayTitle from '../../ui/displayTitle.module.css'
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
  const heading = useRef<HTMLHeadingElement>(null)
  const input = useRef<HTMLInputElement>(null)
  const projectDescription = useId()
  useInitialHeadingFocus(heading)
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
    if (!onToday(issue, statuses, user?.id, query.data?.today)) continue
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
  return <section className={styles.today} data-testid="today">
    <span className={styles.watermark} data-testid="today-watermark" aria-hidden="true">NUCLEUS</span>
    <header className={styles.top}>
      <div><Eyebrow day={query.data?.today} utcFallback={query.data?.utcFallback} scope={all ? 'All workspaces' : ws.name} />
        <h1 className={`${displayTitle.title} ${styles.title}`} ref={heading} tabIndex={-1}>Today</h1><p className={styles.subtitle}>Your work, ready for today.</p></div>
      <div className={styles.topActions}><Switch checked={all} aria-label="All workspaces" onChange={(on) => setTodayAll?.(on)}>All<span className={styles.scopeRest}> workspaces</span></Switch>
        {choices.length > 0 && <Button kind="main" className={styles.newIssue} onClick={() => input.current?.focus()}>New issue</Button>}</div>
    </header>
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
      {unknownProjects.map((entry) => <div key={entry.commandId} className={styles.item} data-testid="today-row">
        <div className={styles.row} data-focus-ring="within inset"><div className={styles.main}><span className={styles.pendingTitle}>{String(entry.payload.title)}</span>{entry.meta?.todayDate && <Due date={entry.meta.todayDate} today={today} />}</div></div>
        {entry.state === 'failed' && <p className={`${rowNote.note} ${rowNote.error}`} role="alert">Couldn’t save {String(entry.payload.title)}. <Button kind="quiet" size="small" onClick={() => issues.retry(entry.commandId)}>Retry</Button> <Button kind="quiet" size="small" onClick={() => issues.discard(entry.commandId)}>Discard</Button></p>}
      </div>)}
    </section>}
    {[...groups.entries()].map(([workspaceId, byProject]) => <div key={workspaceId} onFocusCapture={() => { if (all) setFocusWorkspace(workspaceId) }}>
      {all && <h2 className={styles.workspace}>{org.workspaces.find((w) => w.id === workspaceId)?.name} <span>{[...byProject.values()].reduce((n, g) => n + g.length, 0)}</span></h2>}
      {[...byProject.values()].map((items) => {
        const { project } = items[0]
        const open = !collapsed.includes(project.id)
        const overdue = items.filter(({ issue }) => !!issue.dueDate && issue.dueDate < today).length
        const toggle = (next: boolean) => setCollapsed(next ? collapsed.filter((id) => id !== project.id) : [...collapsed, project.id])
        return <section key={project.id} className={styles.group}>
          <button className={styles.groupHeading} data-testid="today-group-heading" aria-expanded={open} onClick={() => toggle(!open)} onKeyDown={(e) => { if (e.key === 'ArrowLeft' && open) { e.preventDefault(); toggle(false) } else if (e.key === 'ArrowRight' && !open) { e.preventDefault(); toggle(true) } }}>
            <ChevronRightIcon size={14} />
            <ProjectTile projectId={project.id} size={18} />
            <span className={styles.groupName}>{project.name}</span>{' '}
            <small><code>{project.keyPrefix}</code> · {items.length}</small>{' '}
            <small>{overdue} overdue</small>
          </button>
          {open && items.map((item) => <TodayRow key={item.issue.id} item={item} orgId={orgId} today={today} error={errors[item.issue.id]} onChange={(statusId) => {
            setErrors((prev) => ({ ...prev, [item.issue.id]: '' }))
            const to = item.statuses.find((s) => s.id === statusId)
            offerUndo(() => issues.setStatus(orgId, item.issue.id, statusId), movedTo(item.issue, to?.name ?? ''))
          }} />)}
        </section>
      })}
    </div>)}
    {!!query.data?.doneToday && <p className={styles.done}>✓ {query.data.doneToday} done today</p>}
  </section>
}

/** The line over the title: the day, then the workspace. A day taken in UTC says so in its tooltip and to a screen reader. */
function Eyebrow({ day, utcFallback, scope }: { day?: string; utcFallback?: boolean; scope: string }) {
  return <p className={styles.eyebrow} data-testid="today-eyebrow">
    {day && <><DateText date={day} heading note={utcFallback ? '(UTC)' : undefined} tabStop /> · </>}
    <span className={styles.eyebrowScope}>{scope}</span>
  </p>
}

/** A row's due date, relative to the day Today shows. */
function Due({ date, today }: { date: string; today: string }) {
  return <span className={styles.due}><span className={srOnly.srOnly}>Due </span><DueText date={date} late={date < today} today={today} /></span>
}

function TodayRow({ item, orgId, today, error, onChange }: { item: Row; orgId: string; today: string; error?: string; onChange: (id: string) => void }) {
  const { issue, statuses, project } = item
  const issues = useIssues()
  const canEdit = useCan(orgId, { workspaceId: project.workspaceId, projectId: project.id })
  const status = statuses.find((s) => s.id === issue.statusId)
  const failed = issue.failed ? issues.failedFor(issue.id) : undefined
  const overdue = !!issue.dueDate && issue.dueDate < today
  return <div className={styles.item} data-date-row="" data-testid="today-row" data-issue-id={issue.id} data-overdue={overdue || undefined} data-pending={issue.pending || undefined}>
    <div className={styles.row} data-focus-ring="within inset">
      {status && (canEdit && issue.key && !issue.pending && !issue.failed ? <StatusMenu statuses={statuses} current={issue.statusId} triggerProps={{ className: statusStyles.button, 'aria-label': `Status: ${status.name}, change status` }} onChoose={(s) => onChange(s.id)}><StatusIcon category={status.category} label={null} /></StatusMenu> : <StatusIcon category={status.category} label={status.name} />)}
      <div className={styles.main}>
      <span className={styles.key} data-testid="today-key">{issue.key ?? `${project.keyPrefix}-…`}</span>
      {issue.key && !issue.pending && !issue.failed ? <Link data-focus-ring="none" data-date-of-row="" data-issue-opener="" to="/o/$orgId/issue/$issueKey" params={{ orgId, issueKey: issue.key }}>{issue.title}</Link> : <span className={styles.pendingTitle}>{issue.title}</span>}
      {issue.pending && <span className={styles.saving}>Saving…</span>}
      {status && <span className={styles.status} data-testid="today-status" data-category={status.category}>{status.name}</span>}
      {/* The slot stays for No priority, so the columns line up. */}
      <span className={styles.priority}>{issue.priority !== 'none' && <PriorityIcon priority={issue.priority} label={`Priority: ${PRIORITY_NAME[issue.priority]}`} />}</span>
      {issue.dueDate && <Due date={issue.dueDate} today={today} />}
      </div>
    </div>
    {failed && <p className={`${rowNote.note} ${rowNote.error}`} role="alert">Couldn’t save {issue.title}. <Button kind="quiet" size="small" onClick={() => issues.retry(failed.commandId)}>Retry</Button> <Button kind="quiet" size="small" onClick={() => issues.discard(failed.commandId)}>Discard</Button></p>}
    {error && <p className={`${rowNote.note} ${rowNote.error}`} role="alert">{error}</p>}
  </div>
}
