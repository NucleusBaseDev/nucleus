import { useRef, useState } from 'react'
import { useIssues } from '../../../data/issuesHooks'
import { useVersioning } from '../../history'

/**
 * The issue's versions. The title and the description each register how they
 * save what is still being typed (`commitTitle`, `flushDescription`): ⌘S and
 * Restore run both first. `descriptionKey` changes when a version is restored,
 * so the description starts again from it.
 */
export function useIssueVersions({ orgId, issueId, confirmed, canEdit }: { orgId: string; issueId: string; confirmed: boolean; canEdit: boolean }) {
  const issues = useIssues()
  const flushDescription = useRef<() => void>(() => {})
  const commitTitle = useRef<() => void>(() => {})
  const [descriptionKey, setDescriptionKey] = useState(0)
  const v = useVersioning({
    orgId,
    kind: 'issue',
    itemId: issueId,
    flush: () => {
      commitTitle.current()
      flushDescription.current()
    },
    revision: () => issues.issue(orgId, issueId)?.revision,
    isPaused: () => !confirmed || !!issues.staleOf(issueId),
    readOnly: !canEdit,
    onRestored: () => setDescriptionKey((k) => k + 1),
  })
  return { v, commitTitle, flushDescription, descriptionKey }
}
