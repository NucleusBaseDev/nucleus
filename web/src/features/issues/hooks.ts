import { useOrgProjects } from '../../data/issuesHooks'
import { useKbContext } from '../../data/kbContext'

/** Resolves a project by key prefix among the org's projects. */
export function useProjectByKey(projectKey: string) {
  const { orgId, org } = useKbContext()
  const { projects, pending } = useOrgProjects(orgId, org.workspaces)
  const key = projectKey.toUpperCase()
  return { project: projects.find((p) => p.keyPrefix === key), pending }
}
