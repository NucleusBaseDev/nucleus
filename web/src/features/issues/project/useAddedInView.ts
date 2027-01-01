import { useLayoutEffect, useRef } from 'react'
import type { useIssueList } from '../../../data/issuesHooks'
import { showMessage } from '../../../ui/showMessage'
import type { NewIssuePlace } from '../newIssuePlace'

/**
 * Shows the card of an issue added with a column's +, wherever the sort puts
 * it, and says so when the view's filters leave it out. Folded away, or on
 * List by now, it is in the view and has no card. Give what it returns
 * the new issue.
 */
export function useAddedInView({ model, place }: { model: ReturnType<typeof useIssueList>['model']; place: NewIssuePlace | undefined }) {
  const added = useRef<{ id: string; text: string } | null>(null)
  useLayoutEffect(() => {
    if (!added.current || !model) return
    const { id, text } = added.current
    added.current = null
    if (!model.groups.some((g) => g.issues.some((i) => i.id === id))) showMessage({ text })
    else document.querySelector(`[data-testid="board"] [data-issue-id="${id}"]`)?.scrollIntoView?.({ block: 'nearest', inline: 'nearest' })
  }, [model])
  return (id: string, title: string) => {
    if (place) added.current = { id, text: `“${title}” was added ${place.words}, but this view doesn’t show it` }
  }
}
