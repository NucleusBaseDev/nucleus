import { useSingleKeysOn } from '../../../data/preferences'
import { IconButton } from '../../../ui/Button'
import { ChevronDownIcon } from '../../../ui/icons'
import { IssueNavigationStatus } from './IssueNavigationStatus'
import { noStep, stepPosition, type Checking } from './stepActions'
import type { useIssueSteps } from './useIssueSteps'
import styles from './IssueSteps.module.css'

/** The previous and next issue, and the place in the view the issue was opened from. The phone has them in its "⋯" menu (stepActions.tsx). */
export function IssueSteps({ steps, flash, checking }: {
  steps: ReturnType<typeof useIssueSteps>
  checking?: Checking
  /** The arrow to light up: its key was just pressed. */
  flash?: 1 | -1
}) {
  const singleKeys = useSingleKeysOn()
  const { place, status, retry, go } = steps
  return (
    <>
      <span className={styles.arrows}>
        <IconButton size="small" className={styles.step} aria-label="Previous issue" aria-keyshortcuts={singleKeys ? 'K' : undefined} data-flash={flash === -1 || undefined} unavailable={noStep(steps, -1)} onClick={() => go(-1)}>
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
          unavailable={noStep(steps, 1)}
          onClick={() => go(1)}
        >
          <ChevronDownIcon size={15} />
        </IconButton>
      </span>
      {status && <IssueNavigationStatus className={styles.loading} failed={status === 'failed'} retry={retry} />}
      {(checking || place) && (
        <span className={styles.position} data-testid="issue-position">
          {stepPosition(steps, checking)}
        </span>
      )}
    </>
  )
}
