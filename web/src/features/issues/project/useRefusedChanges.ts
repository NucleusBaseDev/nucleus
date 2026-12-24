import { useEffect, useState } from 'react'
import { useIssues } from '../../../data/issuesHooks'

/** Why each issue's last change was refused, by issue id. The data layer snaps the change back; the row or card shows the reason. */
export function useRefusedChanges(orgId: string) {
  const issues = useIssues()
  const [errors, setErrors] = useState<Record<string, string>>({})
  useEffect(
    () =>
      issues.onEvent((e) => {
        if (e.kind === 'rejected' && !e.create && e.orgId === orgId) setErrors((m) => ({ ...m, [e.id]: `Couldn’t change ${e.title || 'the issue'}. ${e.message}` }))
      }),
    [issues, orgId],
  )
  const clearError = (issueId: string) =>
    setErrors((m) => {
      const next = { ...m }
      delete next[issueId]
      return next
    })
  return { errors, clearError }
}
