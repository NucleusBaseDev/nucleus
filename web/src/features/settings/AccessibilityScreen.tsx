import { useIsMutating } from '@tanstack/react-query'
import { useRef } from 'react'
import { singleKeyShortcutsKey, useSingleKeyShortcuts, useUpdateSingleKeyShortcuts } from '../../data/preferences'
import { useSession } from '../../data/queries'
import { useHeadingFocus } from '../../ui/focus'
import { useScreenTitle } from '../../ui/screenTitle'
import settingsScreen from './settingsScreen.module.css'
import button from '../../ui/button.module.css'

export function AccessibilityScreen() {
  const heading = useRef<HTMLHeadingElement>(null)
  useHeadingFocus(heading)
  useScreenTitle('Accessibility')
  const userId = useSession().data?.user?.id
  const query = useSingleKeyShortcuts(userId)
  const update = useUpdateSingleKeyShortcuts(userId)
  const busy = useIsMutating({ mutationKey: singleKeyShortcutsKey(userId ?? ''), exact: true }) > 0
  return <section className={settingsScreen.settingsScreen} aria-labelledby="accessibility-title">
    <h1 className={settingsScreen.screenTitle} id="accessibility-title" ref={heading} tabIndex={-1}>Accessibility</h1>
    <p className={settingsScreen.screenLead}>Choose whether single keys run shortcuts.</p>
    <div>
      {query.isPending && <p>Loading preference…</p>}
      {query.isError && <p role="alert">Your preference couldn’t be loaded. <button type="button" className={`${button.ghostButton} ${button.smallButton}`} onClick={() => void query.refetch()}>Retry</button></p>}
      {query.data && !query.isError && <label>
        <input type="checkbox" checked={query.data.enabled} disabled={busy || !userId} onChange={(e) => update.mutate(e.target.checked)} />{' '}
        Single-key shortcuts
      </label>}
      <p>C, S, J, K and ? never fire while you type. Turn them off to use the palette (⌘K) for every action; ⌘ shortcuts stay on.</p>
      {busy && <p role="status">Saving…</p>}
      {update.isError && <p role="alert">Couldn’t save your preference. Please try again.</p>}
    </div>
  </section>
}
