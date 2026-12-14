import { Link, useNavigate, useRouterState } from '@tanstack/react-router'
import { useCan } from '../../data/access'
import { useOrgProjects } from '../../data/issuesHooks'
import { requestHeadingFocus } from '../../ui/focus'
import { CalendarIcon, KnowIcon, PlusIcon, SearchIcon, TrackIcon } from '../../ui/icons'
import { lastProject, requestQuickAdd, useCurrentPrefix } from '../issues/route'
import { useKbContext } from './context'

export function PhoneNavigation({ openDrawer }: { openDrawer: (from: HTMLButtonElement) => void }) {
  const { orgId, org, ws } = useKbContext()
  const navigate = useNavigate()
  const path = useRouterState({ select: (s) => s.location.pathname.replace(/\/$/, '') })
  const prefix = useCurrentPrefix()
  const { projects } = useOrgProjects(orgId, org.workspaces)
  const local = projects.filter((p) => p.workspaceId === ws.id)
  const remembered = lastProject(orgId, ws.id)
  const project = prefix ? local.find((p) => p.keyPrefix === prefix) : local.find((p) => p.id === remembered) ?? local[0]
  const canEdit = useCan(orgId, { workspaceId: ws.id, projectId: project?.id })
  const workspace = { orgId, wsId: ws.id }
  const today = path === `/o/${orgId}` || path.endsWith('/today')
  const knowledge = path.includes('/page/') || path.endsWith(`/w/${ws.id}`)
  return (
    <nav className="phone-tabs" aria-label="Main">
      <Link to="/o/$orgId/w/$wsId/today" params={workspace} aria-current={today ? 'page' : undefined} onClick={requestHeadingFocus}>
        <CalendarIcon size={20} /> Today
      </Link>
      {project ? (
        <Link to="/o/$orgId/p/$projectKey" params={{ orgId, projectKey: project.keyPrefix }}
          aria-current={prefix ? 'page' : undefined} onClick={requestHeadingFocus}>
          <TrackIcon size={20} /> Projects
        </Link>
      ) : (
        <button type="button" onClick={(event) => openDrawer(event.currentTarget)} aria-haspopup="dialog"><TrackIcon size={20} /> Projects</button>
      )}
      <Link to="/o/$orgId/w/$wsId" params={workspace} activeOptions={{ exact: true }} aria-current={knowledge ? 'page' : undefined} onClick={requestHeadingFocus}>
        <KnowIcon size={20} /> Knowledge
      </Link>
      <Link to="/o/$orgId/search" params={{ orgId }} search={{}} state={{ searchWorkspaceId: ws.id }} aria-current={path.endsWith('/search') ? 'page' : undefined}>
        <SearchIcon size={20} /> Search
      </Link>
      {project && canEdit && (
        <button type="button" className="phone-new btn-primary" aria-label="New issue" onClick={() => {
          requestQuickAdd(project.id)
          if (!prefix || path.includes('/issue/')) {
            void navigate({ to: '/o/$orgId/p/$projectKey', params: { orgId, projectKey: project.keyPrefix } })
          }
        }}>
          <PlusIcon size={24} />
        </button>
      )}
    </nav>
  )
}
