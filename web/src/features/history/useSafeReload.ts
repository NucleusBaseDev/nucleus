import { useEffect, useState } from 'react'
import type { Stale } from '../../data/kb'
import type { Doc } from '../../editor/schema/model'
import { announce } from '../../ui/announce'

/** Only switch trees once the server has kept the exact draft the user saw.
 * Typing while the keep is in flight cancels that reload. */
export function useSafeReload(stale: Stale | undefined, blocked: boolean, keep: () => boolean, reload: () => void) {
  const [requested, setRequested] = useState<Doc>()
  const waiting = !!requested && requested === stale?.local && !stale.keepFailed
  useEffect(() => {
    if (waiting && stale?.kept && !blocked) reload()
  }, [waiting, stale?.kept, blocked, reload])

  return {
    waiting,
    request: () => {
      if (!stale || stale.persisting || blocked || waiting) return
      if (stale.clean || stale.kept) {
        reload()
      } else if (keep()) {
        setRequested(stale.local)
      } else {
        announce('The original revision is unavailable. Copy your text to preserve it.', 'assertive')
      }
    },
  }
}
