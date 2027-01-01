import { Link, useNavigate, useRouterState } from '@tanstack/react-router'
import { useEffect, useRef, useState } from 'react'
import { useCan } from '../../data/access'
import { useOrgProjects } from '../../data/issuesHooks'
import { Button } from '../../ui/Button'
import { requestHeadingFocus } from '../../ui/focus'
import { CalendarIcon, KnowIcon, PlusIcon, SearchIcon, TrackIcon } from '../../ui/icons'
import { useCurrentPrefix } from '../../ui/currentProject'
import { lastProject, requestQuickAdd } from '../issues'
import { todayLabel, useTodayCount } from '../today'
import { useKbContext } from '../../data/kbContext'
import styles from './PhoneNavigation.module.css'

export function PhoneNavigation({ openDrawer }: { openDrawer: (from: HTMLButtonElement) => void }) {
  const { orgId, org, ws } = useKbContext()
  const navigate = useNavigate()
  const path = useRouterState({ select: (s) => s.location.pathname.replace(/\/$/, '') })
  const prefix = useCurrentPrefix()
  const { projects, pending } = useOrgProjects(orgId, org.workspaces)
  const local = projects.filter((p) => p.workspaceId === ws.id)
  const remembered = lastProject(orgId, ws.id)
  const project = prefix ? local.find((p) => p.keyPrefix === prefix) : local.find((p) => p.id === remembered) ?? local[0]
  const canEdit = useCan(orgId, { workspaceId: ws.id, projectId: project?.id })
  const workspace = { orgId, wsId: ws.id }
  const today = path === `/o/${orgId}` || path.endsWith('/today')
  const count = useTodayCount(today)
  const knowledge = path.includes('/page/') || path.endsWith(`/w/${ws.id}`)
  // Not over an issue, a knowledge page or Settings, which have their own actions there.
  const adds = !path.includes('/issue/') && !knowledge && !path.startsWith('/settings/')
  // Projects tapped while the list loads: the path it was tapped
  // on. Once the list is there it opens the project, or the drawer with none;
  // going elsewhere or opening a sheet or menu meanwhile drops it.
  const tappedOn = useRef<string | null>(null)
  const [busyOn, setBusyOn] = useState<string | null>(null)
  if (busyOn !== null && busyOn !== path) setBusyOn(null)
  const projectsTab = useRef<HTMLButtonElement>(null)
  const projectKey = project?.keyPrefix
  useEffect(() => {
    const from = tappedOn.current
    if (from === null || (from === path && !projectKey && pending)) return
    tappedOn.current = null
    if (from !== path || document.querySelector('[role="dialog"], [role="menu"]')) return
    if (projectKey) {
      requestHeadingFocus()
      void navigate({ to: '/o/$orgId/p/$projectKey', params: { orgId, projectKey } })
    } else if (projectsTab.current) openDrawer(projectsTab.current)
  }, [path, projectKey, pending, orgId, navigate, openDrawer])
  return (
    <nav className={styles.phoneTabs} aria-label="Main">
      <Link to="/o/$orgId/w/$wsId/today" params={workspace} aria-current={today ? 'page' : undefined} aria-label={todayLabel(count)} onClick={requestHeadingFocus}>
        <CalendarIcon size={20} /> Today
        {!!count && <span className={styles.count} aria-hidden="true" data-testid="tab-today-count" data-count={count > 99 ? '99+' : count} />}
      </Link>
      {project ? (
        <Link to="/o/$orgId/p/$projectKey" params={{ orgId, projectKey: project.keyPrefix }}
          aria-current={prefix ? 'page' : undefined} onClick={requestHeadingFocus}>
          <TrackIcon size={20} /> Projects
        </Link>
      ) : (
        <button type="button" ref={projectsTab} aria-haspopup={pending ? undefined : 'dialog'} aria-busy={(pending && busyOn === path) || undefined} onClick={(event) => {
          if (!pending) return openDrawer(event.currentTarget)
          tappedOn.current = path
          setBusyOn(path)
        }}><TrackIcon size={20} /> Projects</button>
      )}
      <Link to="/o/$orgId/w/$wsId" params={workspace} activeOptions={{ exact: true }} aria-current={knowledge ? 'page' : undefined} onClick={requestHeadingFocus}>
        <KnowIcon size={20} /> Knowledge
      </Link>
      <Link to="/o/$orgId/search" params={{ orgId }} search={{}} state={{ searchWorkspaceId: ws.id }} aria-current={path.endsWith('/search') ? 'page' : undefined}>
        <SearchIcon size={20} /> Search
      </Link>
      {adds && project && canEdit && (
        <Button kind="main" className={styles.newIssue} data-floating-action="" aria-label="New issue" onClick={() => {
          requestQuickAdd(project.id)
          if (!prefix) void navigate({ to: '/o/$orgId/p/$projectKey', params: { orgId, projectKey: project.keyPrefix } })
        }}>
          <PlusIcon size={24} />
        </Button>
      )}
    </nav>
  )
}
