import { useSingleKeysOn } from '../../../data/preferences'
import { Button, IconButton } from '../../../ui/Button'
import { ChevronDownIcon } from '../../../ui/icons'
import { useIsPhone } from '../../../ui/useIsPhone'
import { CheckPosition } from '../check/CheckPosition'
import { IssueNavigationStatus } from './IssueNavigationStatus'
import type { useIssueSteps } from './useIssueSteps'
import styles from './IssueSteps.module.css'

/** The previous and next issue, and the place in the view the issue was opened from; on the phone, which has no Esc, Back first. */
export function IssueSteps({ steps, flash, checking }: {
  steps: ReturnType<typeof useIssueSteps>
  /** The issue waits for a person: its place among those that wait for the user is shown, if it has one. */
  checking?: { workspaceId: string; issueId: string }
  /** The arrow to light up: its key was just pressed. */
  flash?: 1 | -1
}) {
  const singleKeys = useSingleKeysOn()
  const phone = useIsPhone()
  const { place, status, retry, go, back } = steps
  const inView = place && (place.position ? `${place.position} of ${place.count}` : 'Not in this view')
  return (
    <>
      {phone && (
        <Button kind="quiet" size="small" onClick={back} data-testid="issue-back">
          Back
        </Button>
      )}
      <span className={styles.arrows}>
        <IconButton size="small" className={styles.step} aria-label="Previous issue" aria-keyshortcuts={singleKeys ? 'K' : undefined} data-flash={flash === -1 || undefined} unavailable={place?.previous ? undefined : place ? 'This is the first issue.' : 'The list isn’t loaded.'} onClick={() => go(-1)}>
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
          <ChevronDownIcon size={15} />
        </IconButton>
      </span>
      {status && <IssueNavigationStatus className={styles.loading} failed={status === 'failed'} retry={retry} />}
      {(checking || place) && (
        <span className={styles.position} data-gives-way="" data-testid="issue-position">
          {checking ? <CheckPosition {...checking} otherwise={inView} /> : inView}
        </span>
      )}
    </>
  )
}
