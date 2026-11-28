import { useQueryClient } from '@tanstack/react-query'
import { useRef, useState } from 'react'
import { pointerFocusKey, savePointerFocus, usePointerFocus } from '../../data/preferences'
import { useSession } from '../../data/queries'
import { useHeadingFocus } from '../../ui/focus'
import './settings.css'

export function AccessibilityScreen() {
  const heading = useRef<HTMLHeadingElement>(null)
  useHeadingFocus(heading)
  const session = useSession()
  const userId = session.data?.user?.id
  const preference = usePointerFocus(userId)
  const qc = useQueryClient()
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  async function change(enabled: boolean) {
    if (!userId || busy) return
    setBusy(true)
    setError('')
    try {
      await qc.cancelQueries({ queryKey: pointerFocusKey(userId), exact: true })
      const result = await savePointerFocus(enabled)
      await qc.cancelQueries({ queryKey: pointerFocusKey(userId), exact: true })
      qc.setQueryData(pointerFocusKey(userId), result)
    } catch {
      setError('Couldn’t save your preference. Please try again.')
      // The server may have saved the change even if its response was lost.
      await preference.refetch()
    } finally { setBusy(false) }
  }
  return <section className="settings" aria-labelledby="accessibility-title">
    <h1 className="settings-title" id="accessibility-title" ref={heading} tabIndex={-1}>Accessibility</h1>
    <p className="settings-lead">Choose how focus is highlighted when you use a pointer.</p>
    {preference.isPending && <p>Loading preference…</p>}
    {preference.isError && <p role="alert">Your preference couldn’t be loaded. <button type="button" className="btn-ghost btn-small" onClick={() => void preference.refetch()}>Retry</button></p>}
    {preference.data && !preference.isError && <label>
      <input type="checkbox" checked={preference.data.enabled} disabled={busy} onChange={(e) => void change(e.target.checked)} />{' '}
      Show focus highlighting after pointer interaction
    </label>}
    <p>Keyboard focus is always highlighted.</p>
    {busy && <p role="status">Saving…</p>}
    {error && <p role="alert">{error}</p>}
  </section>
}
