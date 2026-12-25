import { useState } from 'react'
import { useKb, useKbVersion } from '../../data/kbHooks'
import type { DamagedBackup } from '../../data/outbox'
import type { DivergentCopies } from '../../data/queue'
import notice from '../../ui/notice.module.css'
import button from '../../ui/button.module.css'

/** Storage problems affect the whole command queue, across pages and issues. */
export function StorageNotice() {
  const kb = useKb()
  useKbVersion()
  const [retrying, setRetrying] = useState(false)
  const [message, setMessage] = useState('')
  const [downloadedDamaged, setDownloadedDamaged] = useState<DamagedBackup[]>([])
  const [downloadedDivergent, setDownloadedDivergent] = useState<DivergentCopies[]>([])
  if (!kb.queue.storageFailed) return null
  return (
    <div className={notice.notice} role="alert" data-testid="storage-notice">
      <span>Some edits could not be safely stored or recovered. Keep this tab open, check browser storage, and try again.</span>
      <button type="button" className={button.smallPrimary} disabled={retrying} onClick={() => {
        setRetrying(true)
        void kb.retryStorage().finally(() => setRetrying(false))
      }}>
        {retrying ? 'Trying again…' : 'Try again'}
      </button>
      <button type="button" className={`${button.ghostButton} ${button.smallButton}`} onClick={() => {
        setMessage('Reading saved copies…')
        void kb.queue.recoveryCopies().then((copies) => {
          if (!copies.length) { setMessage('No saved copies are currently accessible.'); return }
          const url = URL.createObjectURL(new Blob([JSON.stringify({ copies }, null, 2)], { type: 'application/json' }))
          const link = document.createElement('a')
          link.href = url
          link.download = 'nucleus-recovered-edits.json'
          link.click()
          setTimeout(() => URL.revokeObjectURL(url), 0)
          setMessage('Saved copies downloaded. The originals remain in browser storage.')
        }).catch(() => setMessage('Saved copies could not be read. Try again.'))
      }}>
        Download accessible edits
      </button>
      <button type="button" className={`${button.ghostButton} ${button.smallButton}`} onClick={() => {
        setDownloadedDamaged([])
        setMessage('Reading damaged copies…')
        void kb.queue.damagedBackups().then((copies) => {
          if (!copies.length) { setMessage('No damaged copies with verified ownership are accessible. Unverified records remain untouched and may still block recovery.'); return }
          const url = URL.createObjectURL(new Blob([JSON.stringify({ damagedCopies: copies }, null, 2)], { type: 'application/json' }))
          const link = document.createElement('a')
          link.href = url
          link.download = 'nucleus-damaged-edits.json'
          link.click()
          setTimeout(() => URL.revokeObjectURL(url), 0)
          setDownloadedDamaged(copies)
          setMessage('Damaged copies downloaded. Inspect the file before deciding whether to remove the originals.')
        }).catch(() => setMessage('Damaged copies could not be verified. They remain untouched.'))
      }}>Download damaged copies</button>
      {downloadedDamaged.length > 0 && <button type="button" className={`${button.ghostButton} ${button.smallButton}`} onClick={() => {
        if (!window.confirm('Remove these damaged browser records? Inspect the downloaded file first. A damaged deletion marker will discard its associated command to prevent uncertain replay.')) return
        void kb.queue.removeDownloadedDamaged(downloadedDamaged).then(() => {
          setDownloadedDamaged([])
          setMessage('Downloaded damaged copies removed. Storage recovery retried.')
        }).catch(() => setMessage('Damaged copies changed or could not be verified. They remain untouched.'))
      }}>Remove downloaded damaged copies</button>}
      <button type="button" className={`${button.ghostButton} ${button.smallButton}`} onClick={() => {
        setDownloadedDivergent([])
        setMessage('Reading conflicting copies…')
        void kb.queue.divergentCopies().then((copies) => {
          if (!copies.length) { setMessage('No conflicting copies with verified ownership are accessible.'); return }
          const url = URL.createObjectURL(new Blob([JSON.stringify({ divergentCopies: copies }, null, 2)], { type: 'application/json' }))
          const link = document.createElement('a')
          link.href = url
          link.download = 'nucleus-conflicting-edits.json'
          link.click()
          setTimeout(() => URL.revokeObjectURL(url), 0)
          setDownloadedDivergent(copies)
          setMessage('Both copies downloaded. Inspect and save their contents before removing either from browser storage.')
        }).catch(() => setMessage('Conflicting copies could not be verified. They remain untouched.'))
      }}>Download conflicting copies</button>
      {downloadedDivergent.length > 0 && <button type="button" className={`${button.ghostButton} ${button.smallButton}`} onClick={() => {
        if (!window.confirm('Remove both downloaded copies from browser storage? Neither will be replayed. Preserve the edits from the downloaded file first.')) return
        void kb.queue.discardDownloadedDivergent(downloadedDivergent).then(() => {
          setDownloadedDivergent([])
          setMessage('Downloaded conflicting copies removed. Re-enter any edits you want to keep.')
        }).catch(() => setMessage('Copies changed or could not be verified. They remain protected.'))
      }}>Remove downloaded conflicting copies</button>}
      {message && <span role="status">{message}</span>}
    </div>
  )
}
