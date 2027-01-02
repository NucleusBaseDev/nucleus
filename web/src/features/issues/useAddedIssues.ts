import { useNavigate } from '@tanstack/react-router'
import { useEffect, useRef } from 'react'
import type { ProjectRow } from '../../data/issues'
import { useIssues } from '../../data/issuesHooks'
import { useKbContext } from '../../data/kbContext'
import { requestHeadingFocus } from '../../ui/focus'
import { showMessage } from '../../ui/showMessage'
import { rememberView } from './route'

/**
 * Says what became of an issue that was added away from its list, with the way
 * to it: that it was added, and in place of that when the server refuses it.
 * Give what it returns each new issue.
 */
export function useAddedIssues() {
  const { orgId } = useKbContext()
  const issues = useIssues()
  const navigate = useNavigate()
  const added = useRef(new Map<string, ProjectRow>())
  // An issue that isn't saved has only its row, which offers Retry and Discard: the list shows it without filters.
  const toList = (project: ProjectRow) => {
    rememberView(orgId, project.id, {})
    requestHeadingFocus()
    void navigate({ to: '/o/$orgId/p/$projectKey', params: { orgId, projectKey: project.keyPrefix }, search: {} })
  }
  const open = (id: string, project: ProjectRow) => {
    const issueKey = issues.issue(orgId, id)?.key
    if (issueKey) void navigate({ to: '/o/$orgId/issue/$issueKey', params: { orgId, issueKey } })
    else toList(project)
  }
  const show = useRef(toList)
  useEffect(() => { show.current = toList })
  useEffect(() => issues.onEvent((e) => {
    const project = e.kind === 'rejected' && e.create ? added.current.get(e.id) : undefined
    if (project && e.kind === 'rejected') showMessage({ text: `Couldn’t add “${e.title}” to ${project.name}. ${e.message}`, urgent: true, action: { label: 'Show', run: () => show.current(project) } })
  }), [issues])
  return (id: string, title: string, project: ProjectRow) => {
    added.current.set(id, project)
    showMessage({ text: `“${title}” added to ${project.name}`, action: { label: 'Open', run: () => open(id, project) } })
  }
}
