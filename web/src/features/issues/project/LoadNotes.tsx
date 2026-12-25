import type { useIssueList } from '../../../data/issuesHooks'
import rowNote from '../../../ui/rowNote.module.css'
import button from '../../../ui/button.module.css'

/** Under the issues: that a refresh failed, and the button that loads the next page or retries it. */
export function LoadNotes({ query, onLoadMore }: { query: ReturnType<typeof useIssueList>['query']; onLoadMore: () => void }) {
  return (
    <>
      {query.isError && query.data && (
        <div className={rowNote.note} role="status">Couldn’t refresh issues. <button type="button" className={button.quietButton} onClick={() => void query.refetch()}>Retry</button></div>
      )}
      {query.data?.nextCursor && (
        <div className={rowNote.note} role="status">
          {query.data.loadError && <span>{query.data.loadError} </span>}
          <button type="button" data-retry-issues className={button.quietButton} disabled={query.data.loadingMore || query.isFetching} onClick={onLoadMore}>
            {query.data.loadingMore || query.isFetching ? 'Loading more…' : query.data.loadError ? 'Retry loading more' : 'Load more issues'}
          </button>
        </div>
      )}
    </>
  )
}
