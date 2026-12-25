import { ApiError } from '../../data/client'
import { useKbContext } from '../../data/kbContext'
import { BrandedLoader } from '../../ui/BrandedLoader'
import { IssueView } from './issue/IssueView'
import { useArrowFlash } from './issue/useArrowFlash'
import { useOpenIssue } from './issue/useOpenIssue'
import screenState from '../../ui/screenState.module.css'

/**
 * The full-screen issue view (EXPERIENCE Issue view; `mockups/key-issue.html`):
 * opens the issue with this key, or says why it can't. The view is made anew
 * for each issue.
 */
export function IssueScreen({ issueKey, version }: { issueKey: string; version?: string }) {
  const { orgId } = useKbContext()
  // Kept here, so the arrow stays lit while the destination issue loads.
  const { flash, flashArrow } = useArrowFlash()
  const { ref, row, project } = useOpenIssue(orgId, issueKey)
  if (ref.isPending) return <BrandedLoader />
  if (ref.isError || !row || !project) {
    const gone = ref.isError && ref.error instanceof ApiError && ref.error.code === 'not_found'
    return (
      <div className={screenState.screenState} data-testid="route">
        {gone || !ref.isError ? 'Not found or no access.' : 'This issue could not be loaded.'}
      </div>
    )
  }
  return <IssueView key={issueKey.toUpperCase()} flash={flash} flashArrow={flashArrow} issue={row} project={project} version={version} server={ref.data} />
}
