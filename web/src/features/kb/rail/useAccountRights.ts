import { atLeast, roleFor, useAccess } from '../../../data/access'
import { useOrgProjects } from '../../../data/issuesHooks'
import { useKbContext } from '../../../data/kbContext'
import { useSession } from '../../../data/queries'
import { useCurrentPrefix } from '../../../ui/currentProject'

export type AccountRights = ReturnType<typeof useAccountRights>

/** Which destinations of the account menus the user may open, for the current context. */
export function useAccountRights() {
  const user = useSession().data?.user
  const { orgId, org, ws } = useKbContext()
  const access = useAccess(user?.root ? undefined : orgId).data
  const { projects } = useOrgProjects(orgId, org.workspaces)
  const prefix = useCurrentPrefix()
  const reads = (scope: Parameters<typeof roleFor>[1]) => !!user?.root || (!!access && atLeast(roleFor(access, scope), 'read_only'))
  const edits = (scope: Parameters<typeof roleFor>[1]) => atLeast(roleFor(access, scope), 'editor')
  const project = prefix ? projects.find((p) => p.workspaceId === ws.id && p.keyPrefix === prefix) : undefined
  return {
    /** Users: root and admins. */
    users: !!user?.root || !!user?.managesUsers,
    /** Members: those who administer this organization or something in it. */
    members: !!user?.root || (!!access && (atLeast(access.role, 'admin') || access.grants.some((g) => g.role === 'admin'))),
    trash: !!user?.root || edits({ workspaceId: ws.id, kbId: ws.kbId }) || projects.some((p) => p.workspaceId === ws.id && edits({ projectId: p.id })),
    // Level settings for the current context (FR-19): the levels the user can read.
    instanceLevel: !!user?.root,
    orgLevel: reads({}),
    workspaceLevel: reads({ workspaceId: ws.id }),
    /** The open project, when the user may read its settings. */
    projectLevel: project && reads({ workspaceId: ws.id, projectId: project.id }) ? project : undefined,
  }
}
