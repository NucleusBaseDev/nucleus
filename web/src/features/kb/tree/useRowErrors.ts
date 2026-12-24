import { useEffect, useState } from 'react'
import { useKb } from '../../../data/kbHooks'
import { announce } from '../../../ui/announce'

/** What went wrong with a row, by its id. Refused changes show under their row and are announced. */
export function useRowErrors(orgId: string, homeId: string) {
  const kb = useKb()
  const [errors, setErrors] = useState<Record<string, string>>({})
  useEffect(
    () =>
      kb.onEvent((e) => {
        // Home is no row: the rail shows its refusals, under its purpose.
        if (e.kind !== 'rejected' || e.orgId !== orgId || e.id === homeId) return
        const msg = e.create ? `Couldn’t save ${e.name}. ${e.message}` : e.message
        setErrors((x) => ({ ...x, [e.id]: msg }))
        announce(msg, 'assertive')
      }),
    [kb, orgId, homeId],
  )
  const showError = (id: string, message: string) => setErrors((x) => ({ ...x, [id]: message }))
  const clearError = (id: string) => setErrors((x) => (x[id] ? Object.fromEntries(Object.entries(x).filter(([k]) => k !== id)) : x))
  return { errors, showError, clearError }
}
