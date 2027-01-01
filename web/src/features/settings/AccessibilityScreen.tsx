import { useIsMutating } from '@tanstack/react-query'
import { useId, useRef } from 'react'
import { singleKeyShortcutsKey, useSingleKeyShortcuts, useUpdateSingleKeyShortcuts } from '../../data/preferences'
import { useSession } from '../../data/queries'
import { Button } from '../../ui/Button'
import { useHeadingFocus } from '../../ui/focus'
import { classes } from '../../ui/classes'
import { Switch } from '../../ui/Switch'
import { useScreenTitle } from '../../ui/screenTitle'
import field from '../../ui/field.module.css'
import settingsScreen from './settingsScreen.module.css'

export function AccessibilityScreen() {
  const heading = useRef<HTMLHeadingElement>(null)
  useHeadingFocus(heading)
  useScreenTitle('Accessibility')
  const userId = useSession().data?.user?.id
  const query = useSingleKeyShortcuts(userId)
  const update = useUpdateSingleKeyShortcuts(userId)
  const busy = useIsMutating({ mutationKey: singleKeyShortcutsKey(userId ?? ''), exact: true }) > 0
  const id = useId()
  return <section className={settingsScreen.settingsScreen} aria-labelledby="accessibility-title">
    <h1 className={settingsScreen.screenTitle} id="accessibility-title" ref={heading} tabIndex={-1}>Accessibility</h1>
    <p className={settingsScreen.screenLead}>Choose whether single keys run shortcuts.</p>
    <div>
      {query.isPending && <p>Loading preference…</p>}
      {query.isError && <p role="alert">Your preference couldn’t be loaded. <Button size="small" onClick={() => void query.refetch()}>Retry</Button></p>}
      {query.data && !query.isError && <Switch checked={query.data.enabled} busy={busy || !userId} onChange={(on) => update.mutate(on)} aria-describedby={classes(`${id}-help`, update.isError && `${id}-error`)}>
        Single-key shortcuts
      </Switch>}
      <p id={`${id}-help`}>C, S, J, K and ? never fire while you type. Turn them off to use the palette (⌘K) for every action; ⌘ shortcuts stay on.</p>
      {busy && <p role="status">Saving…</p>}
      {update.isError && <p role="alert" id={`${id}-error`} className={field.fieldError}>Couldn’t save your preference. Please try again.</p>}
    </div>
  </section>
}
