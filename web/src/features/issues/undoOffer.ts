import type { IssueRow } from '../../data/issues'

const name = (issue: IssueRow) => issue.key ?? issue.title

/** The issue's row or card, for the focus after Undo. */
const find = (id: string) => () => document.querySelector<HTMLElement>(`[data-issue-id="${CSS.escape(id)}"] [data-issue-opener]`)

/** The message after a status change or a move to another column, with Undo (useOfferUndo). */
export const movedTo = (issue: IssueRow, place: string) => ({ text: `${name(issue)} moved to ${place}`, find: find(issue.id) })

/**
 * The message after a move to `index` in the order by hand. `where` says among which issues ("in Todo"),
 * `how` the direction when the menu asked for one.
 */
export const movedWithin = (issue: IssueRow, where: string, index: number, how?: 'up' | 'down') =>
  ({ text: `${name(issue)} moved ${how ? `${how} ` : ''}${where}, now position ${index + 1}`, find: find(issue.id) })

/** The message after the issue got another parent, or none. */
export const movedUnder = (issue: IssueRow, parent: string | undefined) =>
  ({ text: parent ? `${name(issue)} moved under ${parent}` : `${name(issue)} moved to the top level`, find: find(issue.id) })

/** The message after Accept or Send back. After Undo the focus is on the title of the issue, or on its row where that shows. */
export const checked = (issue: IssueRow, text: string) =>
  ({ text, find: () => document.querySelector<HTMLElement>(`[data-open-issue="${CSS.escape(issue.id)}"] #issue-title`) ?? find(issue.id)() })

/** The message after trash, for the list that opens next. */
export const trashed = (issue: IssueRow, subIssues: number) => ({
  text: `${name(issue)}${subIssues > 0 ? ` and ${subIssues} sub-issue${subIssues === 1 ? '' : 's'}` : ''} moved to the trash`,
  verb: 'Move to trash',
  staysForNextView: true,
  find: find(issue.id),
})
