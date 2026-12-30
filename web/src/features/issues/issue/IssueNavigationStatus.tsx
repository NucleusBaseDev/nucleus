import button from '../../../ui/button.module.css'

/** Says that the list J and K step through is still loading, or could not load, with a retry. */
export function IssueNavigationStatus({ className, initialError, initialLoaded, incomplete, loadError, retryInitial, retryMore }: {
  className?: string; initialError: boolean; initialLoaded?: boolean; incomplete: boolean; loadError: boolean; retryInitial: () => void; retryMore: () => void
}) {
  if (initialError && !initialLoaded) return <span className={className} data-failed="" role="alert">Issue navigation could not be loaded. <button type="button" className={button.quietButton} onClick={retryInitial}>Retry loading issue navigation</button></span>
  if (!incomplete) return null
  return <span className={className} data-failed={loadError || undefined} role="status">{loadError ? <button type="button" className={button.quietButton} onClick={retryMore}>Retry loading issue navigation</button> : 'Loading issue navigation…'}</span>
}
