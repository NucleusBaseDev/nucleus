import type { ProjectRow } from '../../../data/issues'
import { useSingleKeysOn } from '../../../data/preferences'
import { ChevronDownIcon } from '../../../ui/icons'
import { IssueNavigationStatus } from './IssueNavigationStatus'
import type { useIssueSteps } from './useIssueSteps'
import { Kbd } from '../../../ui/Kbd'
import styles from './IssueSteps.module.css'
import bar from '../../../ui/barButton.module.css'

/** Back, the previous and next issue, and the place in the view the issue was opened from. */
export function IssueSteps({ project, steps, flash }: {
  project: ProjectRow
  steps: ReturnType<typeof useIssueSteps>
  /** The arrow to light up: its key was just pressed. */
  flash?: 1 | -1
}) {
  const singleKeys = useSingleKeysOn()
  const { place, status, retry, go, back } = steps
  return (
    <>
      <button type="button" className={`${bar.barButton} ${styles.back}`} onClick={back} aria-keyshortcuts="Escape" data-testid="issue-back">
        <Kbd aria-hidden="true">Esc</Kbd> Back
      </button>
      <span className={styles.arrows}>
        <button type="button" className={`${bar.barButton} ${styles.step}`} aria-label="Previous issue" aria-keyshortcuts={singleKeys ? 'K' : undefined} data-flash={flash === -1 || undefined} aria-disabled={!place?.previous || undefined} onClick={() => go(-1)}>
          {singleKeys && <Kbd aria-hidden="true">K</Kbd>}
          <span className={styles.up}>
            <ChevronDownIcon size={15} />
          </span>
        </button>
        <button
          type="button"
          className={`${bar.barButton} ${styles.step}`}
          aria-label="Next issue"
          aria-keyshortcuts={singleKeys ? 'J' : undefined}
          data-flash={flash === 1 || undefined}
          aria-disabled={!place?.next || undefined}
          onClick={() => go(1)}
        >
          {singleKeys && <Kbd aria-hidden="true">J</Kbd>}
          <ChevronDownIcon size={15} />
        </button>
      </span>
      {status && <IssueNavigationStatus className={styles.loading} failed={status === 'failed'} retry={retry} />}
      {place && (
        <span className={styles.position} data-testid="issue-position">
          {place.position ? (
            <>
              {place.position} / {place.count}
              <span data-wide-only=""> in {project.name}</span>
            </>
          ) : (
            'Not in this view'
          )}
        </span>
      )}
    </>
  )
}
