import { Link } from '@tanstack/react-router'
import { useContext, useEffect, useRef } from 'react'
import { KbContext } from '../data/kbContext'
import { useRestorableIn, type TrashPlace } from '../data/trash'
import { BrandedLoader } from './BrandedLoader'
import { requestHeadingFocus, useHeadingFocus } from './focus'
import { SearchIcon, TrashIcon } from './icons'
import { useScreenTitle } from './screenTitle'
import button from './button.module.css'
import emptyState from './emptyState.module.css'

/**
 * What a link shows that leads nowhere the user can go (EXPERIENCE State
 * Patterns), with a way on. It never says whether the item is missing or not
 * allowed. Someone who may restore a trashed item is told where it is.
 */
export function NotFound({ item = 'item', id, error }: {
  /** What the link names. */
  item?: 'item' | 'issue' | 'page' | 'project' | 'workspace'
  /** A project's key or a workspace's id. */
  id?: string
  /** The server's answer to reading it. */
  error?: unknown
}) {
  const orgId = useContext(KbContext)?.orgId
  const trashedIn = useRestorableIn(orgId, error, id && (item === 'project' || item === 'workspace') ? { kind: item, id } : undefined)
  // Decided before anything is said, so the heading that takes the focus doesn't change.
  if (trashedIn === undefined) return <BrandedLoader />
  return <Message orgId={orgId} item={item} trashedIn={trashedIn} />
}

function Message({ orgId, item, trashedIn }: { orgId?: string; item: string; trashedIn: TrashPlace | null }) {
  const heading = useRef<HTMLHeadingElement>(null)
  // The content the user expected isn't there: focus says so, however they came.
  useEffect(requestHeadingFocus, [])
  useHeadingFocus(heading)
  useScreenTitle(trashedIn ? 'In the trash' : 'Not found')
  return (
    <section className={emptyState.emptyState} aria-labelledby="not-found-title" data-testid="not-found">
      <span className={emptyState.emptyTile} aria-hidden="true">
        {trashedIn ? <TrashIcon size={18} /> : <SearchIcon size={18} />}
      </span>
      <h1 className={emptyState.emptyTitle} id="not-found-title" ref={heading} tabIndex={-1}>
        {trashedIn ? `This ${item} is in the trash.` : 'There’s nothing to open here.'}
      </h1>
      <p className={emptyState.emptyText}>
        {trashedIn ? 'You can restore it from there.' : `This ${item} doesn’t exist, or you don’t have access to it.`}
      </p>
      <div className={emptyState.emptyActions}>
        {orgId ? (
          <>
            {trashedIn && <OpenTrash orgId={orgId} place={trashedIn} />}
            <Link to="/o/$orgId" params={{ orgId }} className={trashedIn ? button.ghostButton : button.primaryButton}>
              Go to Today
            </Link>
            <Link to="/o/$orgId/search" params={{ orgId }} search={{}} className={button.ghostButton}>
              Search
            </Link>
          </>
        ) : (
          <Link to="/" className={button.primaryButton}>
            Go to the start
          </Link>
        )}
      </div>
    </section>
  )
}

function OpenTrash({ orgId, place }: { orgId: string; place: TrashPlace }) {
  if (place.trashOf === 'workspace')
    return (
      <Link to="/o/$orgId/w/$wsId/trash" params={{ orgId, wsId: place.id }} className={button.primaryButton}>
        Open trash
      </Link>
    )
  const search = place.trashOf === 'org settings' ? { org: orgId, level: 'org' as const } : { org: orgId, level: 'workspace' as const, id: place.id }
  return (
    <Link to="/settings/level" search={search} className={button.primaryButton}>
      Open trash
    </Link>
  )
}
