import button from '../../../ui/button.module.css'

/** Says that the place J and K step from is still being read, or could not be, with a retry. */
export function IssueNavigationStatus({ className, failed, retry }: { className?: string; failed: boolean; retry: () => void }) {
  if (!failed) return <span className={className} role="status">Loading issue navigation…</span>
  return <span className={className} data-failed="" role="alert">Issue navigation could not be loaded. <button type="button" className={button.quietButton} onClick={retry}>Retry loading issue navigation</button></span>
}
