import { BrandedLoader } from '../../ui/BrandedLoader'
import type { ViewSearch } from '../../data/issueView'
import { useSession } from '../../data/queries'
import { useProjectByKey } from './hooks'
import { ProjectView } from './project/ProjectView'
import screenState from '../../ui/screenState.module.css'

/**
 * A project's issues as a list or a board (`mockups/key-board.html`; DESIGN
 * Board & list): filtered, sorted and grouped as the route's search params
 * say (FR-47), remembered per project with the list/board choice. The list
 * groups rows by the chosen field (empty groups collapse to one line) and
 * nests sub-issues under a parent in the same group; the
 * board shows one column per value. Quick-add at the top (`C` focuses it;
 * Enter creates and keeps focus for the next).
 */
export function ProjectScreen({ projectKey, search = {} }: { projectKey: string; search?: ViewSearch }) {
  const userId = useSession().data?.user?.id
  const { project, pending } = useProjectByKey(projectKey)
  if (!project) {
    if (pending) return <BrandedLoader />
    return (
      <div className={screenState.screenState} data-testid="route">
        Not found or no access.
      </div>
    )
  }
  if (!userId) return <BrandedLoader />
  return <ProjectView key={`${userId}.${project.id}`} userId={userId} project={project} search={search} />
}
