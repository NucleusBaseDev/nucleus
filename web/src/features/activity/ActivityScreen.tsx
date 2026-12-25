import { useParams } from '@tanstack/react-router'
import { useRef } from 'react'
import { useHeadingFocus } from '../../ui/focus'
import { useIsPhone } from '../../ui/useIsPhone'
import { useKbContext } from '../../data/kbContext'
import { ActivityFeed } from './ActivityFeed'
import screenState from '../../ui/screenState.module.css'
import listScreen from '../../ui/listScreen.module.css'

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
      <div className={screenState.screenState} data-testid="route">
        Not found or no access.
      </div>
    )
  }
  return (
    <section className={listScreen.listScreen} aria-labelledby="activity-title" data-testid="activity-screen">
      <header className={listScreen.listScreenHead}>
        <h1 className={listScreen.listScreenTitle} id="activity-title" ref={ref} tabIndex={-1}>
          Activity
        </h1>
        <p className={listScreen.listScreenLead}>Everything people and agents created, updated and trashed in {ws.name}.</p>
      </header>
      <ActivityFeed compact={phone} />
    </section>
  )
}
