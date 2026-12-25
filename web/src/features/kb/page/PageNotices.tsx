import { docText, type Stale } from '../../../data/kb'
import type { Doc } from '../../../editor/schema/model'
import { announce } from '../../../ui/announce'
import type { useSafeReload } from '../../history'
import notice from '../../../ui/notice.module.css'
import button from '../../../ui/button.module.css'

/** Someone saved a newer version while this one was edited: Reload it, copy the text, or keep the edits as a version. */
export function StaleNotice({ stale, reload, storageFailed, text, onKeep }: {
  stale: Stale
  reload: ReturnType<typeof useSafeReload>
  storageFailed: boolean
  /** What "Copy my text" copies. */
  text: () => Doc
  onKeep: () => void
}) {
  const copyText = async () => {
    const doc = text()
    try {
      await navigator.clipboard.writeText(docText(doc))
      announce('Copied your text')
    } catch {
      announce('Couldn’t copy. Select the text and copy it instead.', 'assertive')
    }
  }
  return (
    <div className={notice.notice} role="status" data-testid="stale-notice">
      <span>
        This page changed. {stale.latestBy ?? 'Someone'} saved a newer version.
        {stale.persisting && ' Your edits are waiting for browser storage; try again above before reloading.'}
        {stale.keepFailed && ' Your edits could not be kept as a version. Your draft is still here.'}
      </span>
      <span className={notice.noticeActions}>
        <button type="button" className={button.smallPrimary} onClick={reload.request} disabled={reload.waiting || stale.persisting || storageFailed}>
          {reload.waiting ? 'Saving…' : stale.keepFailed ? 'Retry' : 'Reload'}
        </button>
        <button type="button" className={`${button.ghostButton} ${button.smallButton}`} onClick={() => void copyText()}>
          Copy my text
        </button>
        <button type="button" className={`${button.ghostButton} ${button.smallButton}`} disabled={stale.clean || reload.waiting || stale.persisting || storageFailed} onClick={onKeep}>
          Keep latest edits as a version
        </button>
      </span>
    </div>
  )
}

/** After a reload: the user's own edits are in the history. */
export function KeptNotice({ version, onOpenHistory, onDismiss }: { version: number; onOpenHistory: () => void; onDismiss: () => void }) {
  return (
    <div className={notice.notice} role="status" data-testid="kept-notice">
      <span>Your edits were kept as version {version}.</span>
      <span className={notice.noticeActions}>
        <button type="button" className={`${button.ghostButton} ${button.smallButton}`} onClick={onOpenHistory}>
          Open history
        </button>
        <button type="button" className={`${button.ghostButton} ${button.smallButton}`} onClick={onDismiss}>
          Dismiss
        </button>
      </span>
    </div>
  )
}
