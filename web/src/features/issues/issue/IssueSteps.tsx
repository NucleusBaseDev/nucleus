import { useIssues } from '../../../data/issuesHooks'
import type { ProjectRow } from '../../../data/issues'
import { useSingleKeysOn } from '../../../data/preferences'
import { ChevronDownIcon } from '../../../ui/icons'
import { IssueNavigationStatus } from './IssueNavigationStatus'
import type { useIssueSteps } from './useIssueSteps'
import type { IssueListQuery } from './useProjectIssues'
import { Kbd } from '../../../ui/Kbd'
import styles from './IssueSteps.module.css'
import bar from '../../../ui/barButton.module.css'

/** Back, the previous and next issue, and the place in the list. `list` is the project's plain list, whose loading it reports. */
export function IssueSteps({ orgId, project, steps, list, flash }: {
  orgId: string
  project: ProjectRow
  steps: ReturnType<typeof useIssueSteps>
  list: IssueListQuery
  /** The arrow to light up: its key was just pressed. */
  flash?: 1 | -1
}) {
  const singleKeys = useSingleKeysOn()
  const issues = useIssues()
  const { at, count, go, back } = steps
  return (
    <>
      <button type="button" className={`${bar.barButton} ${styles.back}`} onClick={back} aria-keyshortcuts="Escape" data-testid="issue-back">
        <Kbd aria-hidden="true">Esc</Kbd> Back
      </button>
      <span className={styles.arrows}>
        <button type="button" className={`${bar.barButton} ${styles.step}`} aria-label="Previous issue" aria-keyshortcuts={singleKeys ? 'K' : undefined} data-flash={flash === -1 || undefined} aria-disabled={at <= 0 || undefined} onClick={() => go(-1)}>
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
          aria-disabled={at < 0 || at >= count - 1 || undefined}
          onClick={() => go(1)}
        >
          {singleKeys && <Kbd aria-hidden="true">J</Kbd>}
          <ChevronDownIcon size={15} />
        </button>
      </span>
      <IssueNavigationStatus className={styles.loading} initialError={list.isError} initialLoaded={list.data?.loaded} incomplete={list.data?.loaded === false || !!list.data?.nextCursor} loadError={!!list.data?.loadError} retryInitial={() => void list.refetch()} retryMore={() => void issues.loadMore(orgId, project.id)} />
      {at >= 0 && (
        <span className={styles.position} data-testid="issue-position">
          {at + 1} / {count}
          <span data-wide-only=""> in {project.name}</span>
        </span>
      )}
    </>
  )
}
