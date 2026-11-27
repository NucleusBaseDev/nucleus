import { Link } from '@tanstack/react-router'
import { useRef } from 'react'
import { useOrg } from '../../data/queries'
import { BrandedLoader } from '../../ui/BrandedLoader'
import { useHeadingFocus } from '../../ui/focus'
import './auth.css'

/**
 * Placeholder organization home (story 5): the org, its first workspace and
 * the KB's Home folder, with a link to the editor proof page. Today replaces
 * it in a later story.
 */
export function OrgHome({ orgId }: { orgId: string }) {
  const org = useOrg(orgId)
  const ref = useRef<HTMLHeadingElement>(null)
  useHeadingFocus(ref)
  if (org.isPending) return <BrandedLoader />
  if (org.isError) return <p data-testid="route">Not found or no access.</p>
  const ws = org.data.workspaces[0]
  return (
    <section className="org-home" data-testid="org-home">
      <h1 className="org-home-title" ref={ref} tabIndex={-1}>
        {org.data.name}
      </h1>
      {ws && (
        <dl className="org-home-facts">
          <div>
            <dt>Workspace</dt>
            <dd data-testid="workspace-name">{ws.name}</dd>
          </div>
          <div>
            <dt>Knowledge</dt>
            <dd data-testid="kb-home">{ws.kbEnabled && ws.homeFolderId ? 'Home' : 'Off'}</dd>
          </div>
          <div>
            <dt>How you work</dt>
            <dd>{org.data.mode === 'team' ? 'A team' : org.data.mode === 'solo' ? 'Just me' : 'Not chosen yet'}</dd>
          </div>
        </dl>
      )}
      <p>
        <Link to="/editor" className="org-home-link">
          Open the editor
        </Link>
      </p>
    </section>
  )
}
