import type { useHomePurpose } from './useHomePurpose'
import rowNote from '../../../ui/rowNote.module.css'
import button from '../../../ui/button.module.css'
import styles from './HomePurpose.module.css'

/** Under the Knowledge header: Home's purpose, shown to every reader, and a change to it that couldn't be saved. */
export function HomePurpose({ home, collapsed }: { home: ReturnType<typeof useHomePurpose>; collapsed: boolean }) {
  const { purpose, error, failed } = home
  return (
    <>
      {purpose && !collapsed && (
        <p className={styles.homePurpose} data-testid="home-purpose">
          {purpose}
        </p>
      )}
      {(error || failed) && (
        <div className={`${rowNote.note} ${rowNote.error} ${styles.saveProblem}`} data-testid="home-purpose-error">
          <span>Couldn’t save the purpose of Home.{error ? ` ${error}` : ''}</span>
          {failed ? (
            <>
              <button type="button" className={button.quietButton} onClick={failed.retry}>
                Retry
              </button>
              <button type="button" className={button.quietButton} onClick={failed.discard}>
                Discard
              </button>
            </>
          ) : (
            <button type="button" className={button.quietButton} onClick={home.dismiss}>
              Dismiss
            </button>
          )}
        </div>
      )}
    </>
  )
}
