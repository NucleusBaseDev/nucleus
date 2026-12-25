import button from '../../../ui/button.module.css'

/** Says that the list J and K step through is still loading, or could not load, with a retry. */
export function IssueNavigationStatus({ initialError, initialLoaded, incomplete, loadError, retryInitial, retryMore }: {
  initialError: boolean; initialLoaded?: boolean; incomplete: boolean; loadError: boolean; retryInitial: () => void; retryMore: () => void
}) {
  if (initialError && !initialLoaded) return <span role="alert">Issue navigation could not be loaded. <button type="button" className={button.quietButton} onClick={retryInitial}>Retry loading issue navigation</button></span>
  if (!incomplete) return null
  return <span role="status">{loadError ? <button type="button" className={button.quietButton} onClick={retryMore}>Retry loading issue navigation</button> : 'Loading issue navigation…'}</span>
}
