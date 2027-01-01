import { Button } from '../../../ui/Button'
import type { useIssueList } from '../../../data/issuesHooks'
import rowNote from '../../../ui/rowNote.module.css'

/** Under the issues: that a refresh failed, and the button that loads the next page or retries it. */
export function LoadNotes({ query, onLoadMore }: { query: ReturnType<typeof useIssueList>['query']; onLoadMore: () => void }) {
  return (
    <>
      {query.isError && query.data && (
        <div className={rowNote.note} role="status">Couldn’t refresh issues. <Button kind="quiet" size="small" onClick={() => void query.refetch()}>Retry</Button></div>
      )}
      {query.data?.nextCursor && (
        <div className={rowNote.note} role="status">
          {query.data.loadError && <span>{query.data.loadError} </span>}
          <Button data-retry-issues kind="quiet" size="small" busy={query.isFetching || query.data.loadingMore} busyLabel="Loading more…" onClick={onLoadMore}>
            {query.data.loadError ? 'Retry loading more' : 'Load more issues'}
          </Button>
        </div>
      )}
    </>
  )
}
