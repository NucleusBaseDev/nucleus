import { Link, useRouterState } from '@tanstack/react-router'
import { IS_MAC } from '../../ui/commands/catalog'
import { SearchIcon } from '../../ui/icons'
import { useKbContext } from '../../data/kbContext'
import { Kbd } from '../../ui/Kbd'
import navItem from '../../ui/navItem.module.css'

/** The rail's Search nav item (EXPERIENCE rail order: before Activity), with the palette's key cap (FEN-177). */
export function SearchNav() {
  const { orgId, ws } = useKbContext()
  const here = useRouterState({ select: (s) => s.location.pathname.endsWith(`/o/${orgId}/search`) })
  return (
    <div className={navItem.navRow}>
      <Link className={navItem.navItem} data-focus-ring="inset" data-nav-item="" to="/o/$orgId/search" params={{ orgId }} search={{}} state={{ searchWorkspaceId: ws.id }}
        aria-current={here ? 'page' : undefined} data-testid="nav-search">
        <SearchIcon size={17} />
        <span>Search</span>
        <Kbd className={navItem.navKey} aria-hidden="true" data-testid="search-keycap">{IS_MAC ? '⌘K' : 'Ctrl K'}</Kbd>
      </Link>
    </div>
  )
}
