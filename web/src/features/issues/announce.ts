import { useEffect } from 'react'
import { useIssues } from '../../data/issuesHooks'
import { announce } from '../../ui/announce'

/**
 * The issue live-region messages (EXPERIENCE Live regions), wherever the
 * user is in the org: "Created {KEY} {title}" when a quick-add is
 * confirmed, "Couldn't save {title}" (assertive) when refused, and the
 * reason of a refused attribute change (assertive).
 */
export function useIssueAnnouncements(orgId: string) {
  const issues = useIssues()
  useEffect(
    () =>
      issues.onEvent((e) => {
        if (e.orgId !== orgId || e.kind === 'saved') return
        if (e.kind === 'created') announce(`Created ${e.key} ${e.title}`)
        else if (e.create) announce(`Couldn’t save ${e.title}.`, 'assertive')
        else announce(`Couldn’t change ${e.title || 'the issue'}. ${e.message}`, 'assertive')
      }),
    [issues, orgId],
  )
}
