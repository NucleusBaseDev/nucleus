import { useEffect, useState } from 'react'
import { useKb, useKbVersion } from '../../../data/kbHooks'
import { ItemSaveStatus } from '../../edit'
import { Button } from '../../../ui/Button'
import { saveState } from './saveState'

/** Quiet top-right status (EXPERIENCE Save status); routine saves are not announced, a saved version is. */
export function SaveStatus({ pageId, dirty, stale, updatedAt, savedVersion }: { pageId: string; dirty: boolean; stale: boolean; updatedAt?: string; savedVersion: string | null }) {
  const kb = useKb()
  useKbVersion()
  const [now, setNow] = useState(() => Date.now())
  useEffect(() => {
    const t = setInterval(() => setNow(Date.now()), 20_000)
    return () => clearInterval(t)
  }, [])
  const { state, text, savedAt } = saveState({ kb, pageId, dirty, stale, updatedAt, savedVersion, now })
  const failed = kb.failedFor(pageId)
  return (
    <ItemSaveStatus state={state} text={text} savedAt={savedAt} note={state === 'saved' && !!savedVersion}>
      {failed && !dirty && (
        <>
          <Button kind="quiet" size="small" onClick={() => kb.retry(failed.commandId)}>
            Retry
          </Button>
          <Button kind="quiet" size="small" onClick={() => kb.discard(failed.commandId)}>
            Discard
          </Button>
        </>
      )}
    </ItemSaveStatus>
  )
}
