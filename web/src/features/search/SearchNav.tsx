import { Link, useRouterState } from '@tanstack/react-router'
import { SearchIcon } from '../../ui/icons'
import { useKbContext } from '../kb/context'

/** The rail's Search nav item (EXPERIENCE rail order: before Activity). */
export function SearchNav() {
  const { orgId, ws } = useKbContext()
  const here = useRouterState({ select: (s) => s.location.pathname.endsWith(`/o/${orgId}/search`) })
  return (
    <div className="nav-row">
      <Link className="nav-item" to="/o/$orgId/search" params={{ orgId }} search={{}} state={{ searchWorkspaceId: ws.id }}
        aria-current={here ? 'page' : undefined} data-testid="nav-search">
        <SearchIcon size={16} />
        <span>Search</span>
      </Link>
    </div>
  )
}
