import { Link } from '@tanstack/react-router'
import { useRef } from 'react'
import { useHeadingFocus } from '../../ui/focus'
import './auth.css'
import { ArrowRightIcon, BuildingIcon } from '../../ui/icons'

/**
 * No organization yet (DESIGN Feedback → Empty states; EXPERIENCE State
 * Patterns): after "Skip for now", root lands here. Creating one opens the
 * organization step, then "Just me / A team".
 */
export function NoOrg() {
  const ref = useRef<HTMLHeadingElement>(null)
  useHeadingFocus(ref)
  return (
    <section className="empty-state" data-testid="no-org">
      <span className="empty-state-tile" aria-hidden="true">
        <BuildingIcon size={18} />
      </span>
      <h1 className="empty-state-title" ref={ref} tabIndex={-1}>
        No organization yet
      </h1>
      <p className="empty-state-text">Organizations hold your workspaces, projects and pages. Create one when you're ready.</p>
      <Link to="/new-org" className="btn-primary">
        Create organization
        <ArrowRightIcon />
      </Link>
    </section>
  )
}
