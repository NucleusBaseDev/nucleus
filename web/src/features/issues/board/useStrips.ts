import { useState } from 'react'
import type { GroupField, ListGroup } from '../../../data/issueView'

/**
 * Which columns are narrow strips: those folded by hand, which the browser
 * remembers, and those without issues. An empty one opens while a card is
 * dragged, or when the user opens it: until they fold it or leave the board.
 */
export function useStrips({ field, folded, onToggle, isEmpty, dragging }: {
  field: GroupField
  folded: (group: ListGroup) => boolean
  /** Folds or opens it by hand. */
  onToggle: (group: ListGroup) => void
  isEmpty: (group: ListGroup) => boolean
  dragging: boolean
}) {
  const [opened, setOpened] = useState<ReadonlySet<string>>(new Set())
  const id = (g: ListGroup) => `${field}.${g.value}`
  // Without grouping there is one column, which is the board.
  const emptyStrip = (g: ListGroup) => field !== 'none' && isEmpty(g) && !opened.has(id(g))
  const setOpen = (g: ListGroup, open: boolean) => {
    if (opened.has(id(g)) === open) return
    const next = new Set(opened)
    if (open) next.add(id(g))
    else next.delete(id(g))
    setOpened(next)
  }
  const isStrip = (g: ListGroup) => folded(g) || (!dragging && emptyStrip(g))
  const toggle = (g: ListGroup) => {
    const open = isStrip(g)
    // Folding an empty column only makes it the strip it was: nothing to remember.
    if (folded(g) || (!open && !isEmpty(g))) onToggle(g)
    setOpen(g, open && isEmpty(g))
  }
  /** Opens an empty strip and leaves a column folded by hand. */
  const openEmpty = (g: ListGroup) => {
    if (!folded(g) && emptyStrip(g)) setOpen(g, true)
  }
  return { isStrip, toggle, openEmpty }
}
