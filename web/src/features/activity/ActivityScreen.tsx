import { useParams } from '@tanstack/react-router'
import { useRef } from 'react'
import { useHeadingFocus } from '../../ui/focus'
import { useIsPhone } from '../../ui/useIsPhone'
import { useKbContext } from '../../data/kbContext'
import { ActivityFeed } from './ActivityFeed'

/** /o/<org>/w/<workspace>/activity: the workspace's activity on its own screen (EXPERIENCE Workspace activity). */
export function ActivityScreen() {
  const { ws } = useKbContext()
  const { wsId } = useParams({ strict: false }) as { wsId?: string }
  const phone = useIsPhone()
  const ref = useRef<HTMLHeadingElement>(null)
  useHeadingFocus(ref)
  // A link to a workspace this user can't see (or that is gone) never shows another one's feed.
  if (wsId && ws.id !== wsId) {
    return (
      <div className="kb-state" data-testid="route">
        Not found or no access.
      </div>
    )
  }
  return (
    <section className="activity-screen" aria-labelledby="activity-title" data-testid="activity-screen">
      <header className="activity-screen-head">
        <h1 className="activity-title" id="activity-title" ref={ref} tabIndex={-1}>
          Activity
        </h1>
        <p className="activity-sub">Everything people and agents created, updated and trashed in {ws.name}.</p>
      </header>
      <ActivityFeed compact={phone} />
    </section>
  )
}
