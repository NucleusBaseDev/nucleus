import { useEffect, useState } from 'react'
import { useKb, useKbVersion } from '../../../data/kbHooks'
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
    <p className="save-status" data-state={state} data-testid="save-status">
      <i aria-hidden="true" />
      {savedAt ? <time dateTime={new Date(savedAt).toISOString()}>{text}</time> : text}
      {failed && !dirty && (
        <>
          <button type="button" className="tree-note-btn" onClick={() => kb.retry(failed.commandId)}>
            Retry
          </button>
          <button type="button" className="tree-note-btn" onClick={() => kb.discard(failed.commandId)}>
            Discard
          </button>
        </>
      )}
    </p>
  )
}
