import { useCallback, useEffect, useState } from 'react'
import { useIssues } from '../../../data/issuesHooks'

/** Why each issue's last change was refused, by issue id. The data layer snaps the change back; the row or card shows the reason. */
export function useRefusedChanges(orgId: string) {
  const issues = useIssues()
  const [errors, setErrors] = useState<Record<string, string>>({})
  const clearError = useCallback((issueId: string) => {
    setErrors((m) => {
      if (!m[issueId]) return m
      const next = { ...m }
      delete next[issueId]
      return next
    })
  }, [])
  useEffect(
    () =>
      issues.onEvent((e) => {
        if (e.orgId !== orgId) return
        if (e.kind === 'saved' && ['assignee', 'labels', 'priority', 'status'].includes(e.field)) clearError(e.id)
        if (e.kind === 'rejected' && !e.create) setErrors((m) => ({ ...m, [e.id]: `Couldn’t change ${e.title || 'the issue'}. ${e.message}` }))
      }),
    [issues, orgId, clearError],
  )
  return { errors, clearError }
}
