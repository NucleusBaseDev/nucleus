import { filterIssues, filterPages } from '../../data/links'
import type { TitleIndex } from '../../data/linksHooks'
import { readRecent, recentFirst } from '../../data/recents'
import type { FindSuggestions, LinkIssue, LinkPage, LinkSuggestion } from '../../editor/links'
import type { IssueTitleJSON, PageSummaryJSON } from '../../data/client'

type Convert = { page: (p: PageSummaryJSON) => LinkPage; issue: (i: IssueTitleJSON) => LinkIssue }

/**
 * Finds what the editor suggests after [[ and @ in the title index. The open
 * item is always the one opened last, and rarely the one to link to, so it
 * gets no place among the recent ones. The last answer is kept: the list and
 * its keys ask the same question on every keystroke.
 */
export function suggestionFinder(orgId: string, index: TitleIndex | undefined, openItemId: string | undefined, to: Convert): FindSuggestions {
  let asked = ''
  let answer: LinkSuggestion[] = []
  return (kind, query) => {
    if (!index) return undefined
    const recent = readRecent(orgId, kind).filter((id) => id !== openItemId)
    const question = JSON.stringify([kind, query, recent])
    if (question === asked) return answer
    asked = question
    answer =
      kind === 'page'
        ? recentFirst(index.pageList, recent, query, filterPages, (p) => p.name).map((p) => ({ kind, page: to.page(p) }))
        : recentFirst(index.issueList, recent, query, filterIssues, (i) => i.key).map((i) => ({ kind, issue: to.issue(i) }))
    return answer
  }
}
