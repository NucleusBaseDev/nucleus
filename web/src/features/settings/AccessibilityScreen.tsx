import { useQueryClient, type UseQueryResult } from '@tanstack/react-query'
import { useRef, useState } from 'react'
import { pointerFocusKey, savePointerFocus, saveSingleKeyShortcuts, singleKeyShortcutsKey, usePointerFocus, useSingleKeyShortcuts } from '../../data/preferences'
import { useSession } from '../../data/queries'
import { useHeadingFocus } from '../../ui/focus'
import './settings.css'

type Flag = { enabled: boolean }

export function AccessibilityScreen() {
  const heading = useRef<HTMLHeadingElement>(null)
  useHeadingFocus(heading)
  const userId = useSession().data?.user?.id
  return <section className="settings" aria-labelledby="accessibility-title">
    <h1 className="settings-title" id="accessibility-title" ref={heading} tabIndex={-1}>Accessibility</h1>
    <p className="settings-lead">Choose how focus is highlighted when you use a pointer, and whether single keys run shortcuts.</p>
    <PreferenceSwitch
      userId={userId}
      query={usePointerFocus(userId)}
      queryKey={pointerFocusKey}
      save={savePointerFocus}
      label="Show focus highlighting after pointer interaction"
      note="Keyboard focus is always highlighted."
    />
    {/* FEN-80 (FR-55, WCAG 2.1.4): EXPERIENCE Single-key shortcuts switch. */}
    <PreferenceSwitch
      userId={userId}
      query={useSingleKeyShortcuts(userId)}
      queryKey={singleKeyShortcutsKey}
      save={saveSingleKeyShortcuts}
      label="Single-key shortcuts"
      note="C, S, J, K and ? never fire while you type. Turn them off to use the palette (⌘K) for every action; ⌘ shortcuts stay on."
    />
  </section>
}

/**
 * One personal on/off preference: saved at once, the saved value shown; a
 * failed save reads the value again, since the server may have saved it.
 */
function PreferenceSwitch({ userId, query, queryKey, save, label, note }: {
  userId: string | undefined
  query: UseQueryResult<Flag>
  queryKey: (userId: string) => readonly unknown[]
  save: (enabled: boolean) => Promise<Flag>
  label: string
  note: string
}) {
  const qc = useQueryClient()
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  async function change(enabled: boolean) {
    if (!userId || busy) return
    setBusy(true)
    setError('')
    try {
      await qc.cancelQueries({ queryKey: queryKey(userId), exact: true })
      const result = await save(enabled)
      await qc.cancelQueries({ queryKey: queryKey(userId), exact: true })
      qc.setQueryData(queryKey(userId), result)
    } catch {
      setError('Couldn’t save your preference. Please try again.')
      // The server may have saved the change even if its response was lost.
      await query.refetch()
    } finally { setBusy(false) }
  }
  return <div className="settings-pref">
    {query.isPending && <p>Loading preference…</p>}
    {query.isError && <p role="alert">Your preference couldn’t be loaded. <button type="button" className="btn-ghost btn-small" onClick={() => void query.refetch()}>Retry</button></p>}
    {query.data && !query.isError && <label>
      <input type="checkbox" checked={query.data.enabled} disabled={busy} onChange={(e) => void change(e.target.checked)} />{' '}
      {label}
    </label>}
    <p>{note}</p>
    {busy && <p role="status">Saving…</p>}
    {error && <p role="alert">{error}</p>}
  </div>
}
