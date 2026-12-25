/** Where a dragged card would land: the place among the column's other cards, NO_PLACE over a tab or a folded column. */
export type DropPlace = { column: string; index: number }
export const NO_PLACE = -1

/** The place under the pointer, if that is over a column or a column's tab. */
export function dropPlaceAt(x: number, y: number, draggedId: string): DropPlace | null {
  const hit = document.elementFromPoint(x, y)?.closest<HTMLElement>('[data-drop]')
  if (!hit) return null
  if (!hit.querySelector('[data-cards]')) return { column: hit.dataset.drop ?? '', index: NO_PLACE }
  // The first pointer move runs before React marks the dragged card in the DOM.
  const cards = [...hit.querySelectorAll<HTMLElement>('[data-cards] > [data-issue-id]')].filter((c) => c.dataset.issueId !== draggedId)
  const index = cards.findIndex((c) => {
    const r = c.getBoundingClientRect()
    return y < r.top + r.height / 2
  })
  return { column: hit.dataset.drop ?? '', index: index < 0 ? cards.length : index }
}
