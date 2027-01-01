import type { Stale } from '../../../data/kb'
import { docText } from '../../../data/kb'
import { Button } from '../../../ui/Button'
import { announce } from '../../../ui/announce'
import type { useSafeReload } from '../../history'
import notice from '../../../ui/notice.module.css'

/** Someone saved a newer version while this one was edited: Reload it, copy the text, or keep the edits as a version. */
export function StaleNotice({ stale, reload, storageFailed, onKeep }: {
  stale: Stale
  reload: ReturnType<typeof useSafeReload>
  storageFailed: boolean
  onKeep: () => void
}) {
  return (
    <div className={notice.notice} role="status" data-testid="stale-notice">
      <span>
        This issue changed. {stale.latestBy ?? 'Someone'} saved a newer version.
        {stale.persisting && ' Your edits are waiting for browser storage; try again above before reloading.'}
        {stale.keepFailed && ' Your edits could not be kept as a version. Your draft is still here.'}
      </span>
      <span className={notice.noticeActions}>
        <Button kind="main" size="small" onClick={reload.request} busy={reload.waiting} busyLabel="Saving…" unavailable={stale.persisting || storageFailed ? 'Your edits are waiting for browser storage.' : undefined}>
          {stale.keepFailed ? 'Retry' : 'Reload'}
        </Button>
        <Button size="small" onClick={() => {
          void navigator.clipboard.writeText(docText(stale.local)).then(() => announce('Copied your text')).catch(() => announce('Couldn’t copy. Select the text and copy it instead.', 'assertive'))
        }}>Copy my text</Button>
        <Button size="small" unavailable={reload.waiting ? 'The newer version is on its way.' : stale.persisting || storageFailed ? 'Your edits are waiting for browser storage.' : stale.clean ? 'You have no edits to keep.' : undefined} onClick={onKeep}>Keep latest edits as a version</Button>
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
        <Button size="small" onClick={onOpenHistory}>
          Open history
        </Button>
        <Button size="small" onClick={onDismiss}>
          Dismiss
        </Button>
      </span>
    </div>
  )
}
