import type { useHomePurpose } from './useHomePurpose'

/** Under the Knowledge header: Home's purpose, shown to every reader, and a change to it that couldn't be saved. */
export function HomePurpose({ home, collapsed }: { home: ReturnType<typeof useHomePurpose>; collapsed: boolean }) {
  const { purpose, error, failed } = home
  return (
    <>
      {purpose && !collapsed && (
        <p className="kb-purpose" data-testid="home-purpose">
          {purpose}
        </p>
      )}
      {(error || failed) && (
        <div className="tree-note tree-failed kb-purpose-failed" data-testid="home-purpose-error">
          <span>Couldn’t save the purpose of Home.{error ? ` ${error}` : ''}</span>
          {failed ? (
            <>
              <button type="button" className="tree-note-btn" onClick={failed.retry}>
                Retry
              </button>
              <button type="button" className="tree-note-btn" onClick={failed.discard}>
                Discard
              </button>
            </>
          ) : (
            <button type="button" className="tree-note-btn" onClick={home.dismiss}>
              Dismiss
            </button>
          )}
        </div>
      )}
    </>
  )
}
