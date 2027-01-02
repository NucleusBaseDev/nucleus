import { useNavigate } from '@tanstack/react-router'
import { ScreenHeader } from '../../ui/ScreenHeader'
import { useScreenTitle } from '../../ui/screenTitle'
import { useIsPhone } from '../../ui/useIsPhone'
import { useKbContext } from '../../data/kbContext'
import { ActivityFeed } from './ActivityFeed'
import { ActivityChips, ActivityFilters } from './ActivityFilters'
import type { ActivityChoice } from './filters'
import { useFeed } from './useFeed'
import listScreen from '../../ui/listScreen.module.css'

/** /o/<org>/w/<workspace>/activity: the workspace's activity on its own screen (EXPERIENCE Activity feed). Its address holds the filters. */
export function ActivityScreen({ choice }: { choice: ActivityChoice }) {
  const { orgId, ws } = useKbContext()
  const navigate = useNavigate()
  const phone = useIsPhone()
  const feed = useFeed(choice)
  useScreenTitle('Activity')
  const choose = (search: ActivityChoice) =>
    void navigate({ to: '/o/$orgId/w/$wsId/activity', params: { orgId, wsId: ws.id }, search, state: true, replace: true })
  return (
    <section className={listScreen.listScreen} aria-labelledby="activity-title" data-testid="activity-screen">
      <ScreenHeader id="activity-title" title="Activity">
        <ActivityFilters choice={choice} onChoice={choose} entries={feed.entries} inStrip />
      </ScreenHeader>
      {phone && <ActivityChips choice={choice} onChoice={choose} entries={feed.entries} />}
      <ActivityFeed feed={feed} filtered={Object.keys(choice).length > 0} />
    </section>
  )
}
