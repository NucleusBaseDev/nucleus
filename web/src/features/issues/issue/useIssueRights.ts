import { useCan, useCanDecided } from '../../../data/access'
import type { IssueRow, ProjectRow } from '../../../data/issues'
import { useSession } from '../../../data/queries'

/** What the signed-in user may do with the issue. */
export function useIssueRights(orgId: string, issue: IssueRow, project: ProjectRow) {
  const scope = { workspaceId: project.workspaceId, projectId: project.id }
  // Read-only: no Edit, title, status, ticking, Save version or Restore (FR-10).
  const decided = useCanDecided(orgId, scope)
  const canEdit = decided ?? false
  const userId = useSession().data?.user?.id
  const canAdmin = useCan(orgId, scope, 'admin')
  return {
    canEdit,
    /** The role is known, and it does not allow editing. */
    editRefused: decided === false,
    canAdmin,
    /** An Editor trashes the issues they created, an Admin any (AD-4). */
    canTrash: canAdmin || (canEdit && !!issue.createdBy && issue.createdBy === userId),
    userId,
  }
}
