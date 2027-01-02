import { useIsMutating } from '@tanstack/react-query'
import { useId } from 'react'
import { singleKeyShortcutsKey, useSingleKeyShortcuts, useUpdateSingleKeyShortcuts } from '../../data/preferences'
import { useSession } from '../../data/queries'
import { Button } from '../../ui/Button'
import { classes } from '../../ui/classes'
import { Switch } from '../../ui/Switch'
import field from '../../ui/field.module.css'
import hint from '../../ui/hint.module.css'
import { SettingsScreen } from './SettingsScreen'

export function AccessibilityScreen() {
  const userId = useSession().data?.user?.id
  const query = useSingleKeyShortcuts(userId)
  const update = useUpdateSingleKeyShortcuts(userId)
  const busy = useIsMutating({ mutationKey: singleKeyShortcutsKey(userId ?? ''), exact: true }) > 0
  const id = useId()
  return (
    <SettingsScreen title="Accessibility" lead="Choose whether single keys run shortcuts." testId="accessibility-screen">
      {query.isPending && <p className={hint.quietNote}>Loading preference…</p>}
      {query.isError && <p role="alert">Your preference couldn’t be loaded. <Button size="small" onClick={() => void query.refetch()}>Retry</Button></p>}
      {query.data && !query.isError && <Switch checked={query.data.enabled} busy={busy || !userId} onChange={(on) => update.mutate(on)} aria-describedby={classes(`${id}-help`, update.isError && `${id}-error`)}>
        Single-key shortcuts
      </Switch>}
      <p className={hint.helpText} id={`${id}-help`}>C, S, J, K and ? never fire while you type. Turn them off to use the palette (⌘K) for every action; ⌘ shortcuts stay on.</p>
      {busy && <p role="status" className={hint.helpText}>Saving…</p>}
      {update.isError && <p role="alert" id={`${id}-error`} className={field.fieldError}>Couldn’t save your preference. Please try again.</p>}
    </SettingsScreen>
  )
}
