import { useQueryClient } from '@tanstack/react-query'
import { Link, useNavigate } from '@tanstack/react-router'
import { useRef } from 'react'
import { signOut, useSession } from '../../data/queries'
import { announce } from '../../ui/announce'
import { useHeadingFocus } from '../../ui/focus'
import './auth.css'
import { ArrowRightIcon, BuildingIcon, SignOutIcon } from '../../ui/icons'

/**
 * No organization (DESIGN Feedback → Empty states; EXPERIENCE State
 * Patterns). Root lands here after "Skip for now": creating one opens the
 * organization step, and "Manage users" opens Users. A holder of the
 * create-organization permission (FR-11) sees the same, with Manage users
 * only if they manage users. Anyone else has no role anywhere yet: they are
 * told who can add them, and can sign out.
 */
export function NoOrg() {
  const ref = useRef<HTMLHeadingElement>(null)
  useHeadingFocus(ref)
  const session = useSession()
  const user = session.data?.user
  // Nothing until the session says who this is: never root's view by default.
  if (!user) return null
  if (!user.root && !user.createsOrgs) return <NoAccess />
  return (
    <section className="empty-state" data-testid="no-org">
      <span className="empty-state-tile" aria-hidden="true">
        <BuildingIcon size={18} />
      </span>
      <h1 className="empty-state-title" ref={ref} tabIndex={-1}>
        No organization yet
      </h1>
      <p className="empty-state-text">Organizations hold your workspaces, projects and pages. Create one when you're ready.</p>
      <div className="empty-state-actions">
        <Link to="/new-org" className="btn-primary">
          Create organization
          <ArrowRightIcon />
        </Link>
        {(user.root || user.managesUsers) && (
          <Link to="/settings/users" className="btn-ghost" data-testid="manage-users">
            Manage users
          </Link>
        )}
        {user.root && (
          <Link to="/settings/level" search={{ level: 'instance' }} className="btn-ghost">
            Instance settings
          </Link>
        )}
      </div>
    </section>
  )
}

/** EXPERIENCE: no access yet. Nothing to show until someone grants a role. */
function NoAccess() {
  const ref = useRef<HTMLHeadingElement>(null)
  useHeadingFocus(ref)
  const qc = useQueryClient()
  const navigate = useNavigate()
  const onSignOut = async () => {
    try {
      await signOut(qc)
      void navigate({ to: '/login' })
    } catch {
      announce('Couldn’t sign out. Try again.', 'assertive')
    }
  }
  return (
    <section className="empty-state" data-testid="no-access">
      <span className="empty-state-tile" aria-hidden="true">
        <BuildingIcon size={18} />
      </span>
      <h1 className="empty-state-title" ref={ref} tabIndex={-1}>
        You don't have access to anything yet.
      </h1>
      <p className="empty-state-text">Someone who runs this space can add you to an organization, workspace or project. It will show up here when they do.</p>
      <button type="button" className="btn-ghost" onClick={() => void onSignOut()} data-testid="no-access-sign-out">
        <SignOutIcon size={15} /> Sign out
      </button>
    </section>
  )
}
