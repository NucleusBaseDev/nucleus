import { ScreenHeader } from '../../ui/ScreenHeader'
import { useScreenTitle } from '../../ui/screenTitle'
import { useIsPhone } from '../../ui/useIsPhone'
import { useKbContext } from '../../data/kbContext'
import { ActivityFeed } from './ActivityFeed'
import listScreen from '../../ui/listScreen.module.css'

/** /o/<org>/w/<workspace>/activity: the workspace's activity on its own screen (EXPERIENCE Workspace activity). */
export function ActivityScreen() {
  const { ws } = useKbContext()
  const phone = useIsPhone()
  useScreenTitle('Activity')
  return (
    <section className={listScreen.listScreen} aria-labelledby="activity-title" data-testid="activity-screen">
      <ScreenHeader id="activity-title" title="Activity" summary={`Everything people and agents created, updated and trashed in ${ws.name}.`} />
      <ActivityFeed compact={phone} />
    </section>
  )
}
