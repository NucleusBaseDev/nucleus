import { useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { accountErrorCopy, setUserActive } from '../../data/access'
import type { UserJSON } from '../../data/client'
import { announce } from '../../ui/announce'
import { Confirm } from '../../ui/Confirm'

/** "2 sessions and 1 access token ended.", or nothing when there were none. */
function ended(sessions: number, tokens: number): string {
  const parts = [
    sessions && `${sessions} ${sessions === 1 ? 'session' : 'sessions'}`,
    tokens && `${tokens} ${tokens === 1 ? 'access token' : 'access tokens'}`,
  ].filter(Boolean)
  return parts.length ? ` ${parts.join(' and ')} ended.` : ''
}

/**
 * Asks before a person is deactivated (EXPERIENCE Settings › Users; FR-9),
 * and says what ends and what stays. `onClose` gets what happened, in words.
 */
export function DeactivateDialog({ user, onClose, returnFocus }: { user: UserJSON; onClose: (done?: string) => void; returnFocus: () => void }) {
  const qc = useQueryClient()
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string>()

  const confirm = async () => {
    setBusy(true)
    setError(undefined)
    try {
      const r = await setUserActive(qc, user.id, false)
      const text = `${user.username} is deactivated.${ended(r.sessionsEnded, r.tokensRevoked)}`
      announce(text)
      onClose(text)
    } catch (err) {
      const text = accountErrorCopy(err)
      setError(text)
      announce(text, 'assertive')
      setBusy(false)
    }
  }

  return (
    <Confirm
      title={`Deactivate ${user.username}?`}
      testId="deactivate-dialog"
      action="Deactivate"
      busy={busy}
      busyLabel="Deactivating…"
      error={error}
      returnFocus={returnFocus}
      onCancel={() => onClose()}
      onConfirm={() => void confirm()}
    >
      They are signed out everywhere at once and can’t sign in. Their access tokens end for good. Their name, their roles and the issues assigned to them stay. You can activate them again; they then need new access tokens.
    </Confirm>
  )
}
