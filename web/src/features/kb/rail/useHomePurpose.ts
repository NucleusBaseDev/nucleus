import { useEffect, useState } from 'react'
import { useKb, useKbVersion, type TreeModel } from '../../../data/kbHooks'
import { announce } from '../../../ui/announce'

/** Home's purpose (FR-35), and what came of the last change to it. */
export function useHomePurpose(orgId: string, model: TreeModel | undefined) {
  const kb = useKb()
  useKbVersion()
  const homeId = model?.homeId
  const purpose = homeId ? (model?.folders.get(homeId)?.purpose ?? '') : ''
  // Kept with the Home it is about: another workspace's Home shows none.
  const [refusal, setRefusal] = useState<{ homeId: string; message: string } | null>(null)
  const error = refusal && refusal.homeId === homeId ? refusal.message : null
  const failed = homeId ? kb.failedFor(homeId) : undefined
  // The tree leaves Home's refusals to the rail.
  useEffect(
    () =>
      kb.onEvent((e) => {
        if (e.kind !== 'rejected' || e.orgId !== orgId || e.id !== homeId) return
        setRefusal({ homeId: e.id, message: e.message })
        announce(`Couldn’t save the purpose of Home. ${e.message}`, 'assertive')
      }),
    [kb, orgId, homeId],
  )
  const dismiss = () => setRefusal(null)
  const save = (home: string, next: string) => {
    dismiss()
    kb.setFolderPurpose(orgId, home, next)
    announce(next ? 'Saved the purpose of Home' : 'Cleared the purpose of Home')
  }
  return {
    purpose,
    /** Why the server refused the last change, until dismissed. */
    error,
    /** The change that could not be sent; it can be tried again or dropped. */
    failed: failed && {
      retry: () => {
        dismiss()
        kb.retry(failed.commandId)
      },
      discard: () => {
        dismiss()
        kb.discard(failed.commandId)
      },
    },
    dismiss,
    save,
  }
}
