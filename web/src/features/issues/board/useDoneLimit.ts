import { useState } from 'react'
import type { IssueRow } from '../../../data/issues'
import type { GroupField, ListGroup } from '../../../data/issueView'

/** The Done column shows issues done in the last 7 days until "Show all done" (EXPERIENCE Board card). */
export const DONE_DAYS = 7
const DAY_MS = 86_400_000

/** Which cards a column shows: a Done column only the recent ones, until `showAll`. */
export function useDoneLimit(field: GroupField) {
  const [showAll, setShowAll] = useState(false)
  // "The last 7 days" counts from when the board opened.
  const [now] = useState(() => Date.now())
  const recent = (r: IssueRow) => !r.doneAt || now - Date.parse(r.doneAt) <= DONE_DAYS * DAY_MS
  const isDoneColumn = (g: ListGroup) => field === 'status' && g.status?.category === 'done'
  const cardsOf = (g: ListGroup) => (isDoneColumn(g) && !showAll ? g.issues.filter(recent) : g.issues)
  return { cardsOf, isDoneColumn, showAll, setShowAll }
}
