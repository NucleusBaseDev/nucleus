import { useRef } from 'react'
import { useHeadingFocus } from '../../ui/focus'
import { useScreenTitle } from '../../ui/screenTitle'
import { useIsPhone } from '../../ui/useIsPhone'
import { useKbContext } from '../../data/kbContext'
import { ActivityFeed } from './ActivityFeed'
import listScreen from '../../ui/listScreen.module.css'

/** /o/<org>/w/<workspace>/activity: the workspace's activity on its own screen (EXPERIENCE Workspace activity). */
export function ActivityScreen() {
  const { ws } = useKbContext()
  const phone = useIsPhone()
  const ref = useRef<HTMLHeadingElement>(null)
  useHeadingFocus(ref)
  useScreenTitle('Activity')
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
