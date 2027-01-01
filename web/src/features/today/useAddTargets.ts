import { atLeast, roleFor, useAccess } from '../../data/access'
import { useOrgProjects } from '../../data/issuesHooks'
import { useKbContext } from '../../data/kbContext'
import { useSession } from '../../data/queries'
import { lastProject } from '../issues'

/**
 * The projects an issue can be added to from Today, and the one chosen at
 * first: the last opened of `workspaceId`. `undecided` while it isn't known
 * whether there is one.
 */
export function useAddTargets(all: boolean, workspaceId: string) {
  const { orgId, org, ws } = useKbContext()
  const { projects, pending } = useOrgProjects(orgId, org.workspaces)
  const user = useSession().data?.user
  const access = useAccess(orgId)
  const choices = projects.filter((p) => (all || p.workspaceId === ws.id) && !user?.root && !!access.data && atLeast(roleFor(access.data, { workspaceId: p.workspaceId, projectId: p.id }), 'editor'))
  const at = all ? workspaceId : ws.id
  const preferred = lastProject(orgId, at)
  const first = choices.find((p) => p.id === preferred) ?? choices.find((p) => p.workspaceId === at) ?? choices[0]
  return { choices, first, undecided: !first && (pending || access.isPending) }
}
