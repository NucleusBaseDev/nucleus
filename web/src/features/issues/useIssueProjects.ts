import { atLeast, roleFor, useAccess } from '../../data/access'
import type { ProjectRow } from '../../data/issues'
import { useOrgProjects } from '../../data/issuesHooks'
import { useKbContext } from '../../data/kbContext'
import { useSession } from '../../data/queries'
import { useCurrentPrefix } from '../../ui/currentProject'
import { lastProject } from './route'

/**
 * The projects of the workspace in use that the user may add an issue to, and
 * the one to start with: the project on the screen, else the one opened last.
 * `undecided` while it isn't known whether there is one. `anywhere` is that
 * one, or with none here one of another workspace.
 */
export function useIssueProjects() {
  const { orgId, org, ws } = useKbContext()
  const { projects, pending } = useOrgProjects(orgId, org.workspaces)
  const root = !!useSession().data?.user?.root
  const access = useAccess(root ? undefined : orgId)
  const prefix = useCurrentPrefix()
  // Without an answer about the roles the server judges, as for every control.
  const may = (p: ProjectRow) => root || (access.data ? atLeast(roleFor(access.data, { workspaceId: p.workspaceId, projectId: p.id }), 'editor') : access.isError)
  const choices = projects.filter((p) => p.workspaceId === ws.id && may(p))
  const remembered = lastProject(orgId, ws.id)
  const first = choices.find((p) => p.keyPrefix === prefix) ?? choices.find((p) => p.id === remembered) ?? choices[0]
  return { choices, first, anywhere: first ?? projects.find(may), undecided: !first && (pending || (!root && access.isPending)) }
}
