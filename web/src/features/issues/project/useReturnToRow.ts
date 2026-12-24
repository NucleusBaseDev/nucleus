import { useLayoutEffect, useRef } from 'react'
import { nestedUnder } from '../../../data/issueNesting'
import type { ProjectRow } from '../../../data/issues'
import type { useIssueList } from '../../../data/issuesHooks'
import { peekReturnFocus, takeListScroll, takeReturnFocus, type ListMode, type useGroupFolds } from '../route'
import type { useNestFolds } from '../useNestFolds'

/**
 * Back from an issue: the view's scroll and the originating row or card
 * return. What hides the row is opened first: its folded group, its closed
 * parents, the pages not loaded yet. Moving focus meanwhile gives it up.
 */
export function useReturnToRow({ project, mode, model, data, loadMore, folds, nests }: {
  project: ProjectRow
  mode: ListMode
  model: ReturnType<typeof useIssueList>['model']
  data: ReturnType<typeof useIssueList>['query']['data']
  loadMore: () => void
  folds: ReturnType<typeof useGroupFolds>
  nests: ReturnType<typeof useNestFolds>
}) {
  const { folded, setFolded } = folds
  const { closed, setClosed } = nests
  const waitingForReturnFocus = useRef(false)
  useLayoutEffect(() => {
    const moved = () => {
      if (!waitingForReturnFocus.current) return
      waitingForReturnFocus.current = false
      takeReturnFocus()
    }
    document.addEventListener('focusin', moved)
    return () => document.removeEventListener('focusin', moved)
  }, [])
  useLayoutEffect(() => {
    if (!model) return
    const opener = (id: string) => document.querySelector<HTMLElement>(`[data-issue-id="${id}"] .issue-row-main, [data-issue-id="${id}"] .board-card-main`)
    const pendingId = peekReturnFocus()
    const pendingRow = pendingId ? opener(pendingId) : null
    if (pendingId && !pendingRow) {
      const destination = model.groups.find((group) => folded(group) && group.issues.some((issue) => issue.id === pendingId))
      if (destination) {
        setFolded([destination], false)
        return
      }
      const over = mode === 'list' ? model.groups.flatMap((g) => g.issues.filter((i) => i.id === pendingId).flatMap((i) => nestedUnder(g.issues, i))).filter(closed) : []
      if (over.length) {
        setClosed(over, false)
        return
      }
    }
    if (pendingId && !pendingRow && (data?.loaded === false || data?.nextCursor)) {
      waitingForReturnFocus.current = true
      loadMore()
      return
    }
    waitingForReturnFocus.current = false
    const scroll = takeListScroll(project.keyPrefix)
    const box = document.getElementById('content')
    if (box && scroll) box.scrollTop = scroll.top
    const board = document.querySelector<HTMLElement>('[data-testid="board"] .board-columns')
    if (board && scroll) board.scrollLeft = scroll.left
    const id = takeReturnFocus()
    const row = id ? opener(id) : null
    if (!row) return
    document.documentElement.removeAttribute('data-navigation-focus')
    row.focus({ preventScroll: true })
  }, [project.id, project.keyPrefix, model, data, loadMore, folded, setFolded, mode, closed, setClosed])
}
