import type { ProjectRow } from '../../../data/issues'
import { useSingleKeysOn } from '../../../data/preferences'
import { Button, IconButton } from '../../../ui/Button'
import { ChevronDownIcon } from '../../../ui/icons'
import { IssueNavigationStatus } from './IssueNavigationStatus'
import type { useIssueSteps } from './useIssueSteps'
import { Kbd } from '../../../ui/Kbd'
import styles from './IssueSteps.module.css'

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
      <Button kind="quiet" size="small" className={styles.back} onClick={back} aria-keyshortcuts="Escape" data-testid="issue-back">
        <Kbd aria-hidden="true">Esc</Kbd> Back
      </Button>
      <span className={styles.arrows}>
        <IconButton size="small" className={styles.step} aria-label="Previous issue" aria-keyshortcuts={singleKeys ? 'K' : undefined} data-flash={flash === -1 || undefined} unavailable={place?.previous ? undefined : place ? 'This is the first issue.' : 'The list isn’t loaded.'} onClick={() => go(-1)}>
          {singleKeys && <Kbd aria-hidden="true">K</Kbd>}
          <span className={styles.up}>
            <ChevronDownIcon size={15} />
          </span>
        </IconButton>
        <IconButton
          size="small"
          className={styles.step}
          aria-label="Next issue"
          aria-keyshortcuts={singleKeys ? 'J' : undefined}
          data-flash={flash === 1 || undefined}
          unavailable={place?.next ? undefined : place ? 'This is the last issue.' : 'The list isn’t loaded.'}
          onClick={() => go(1)}
        >
          {singleKeys && <Kbd aria-hidden="true">J</Kbd>}
          <ChevronDownIcon size={15} />
        </IconButton>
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
