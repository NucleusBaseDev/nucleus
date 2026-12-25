import styles from './BoardCard.module.css'

/** Adds a copy of the card to the page, over it, for the pointer to carry. */
export function raiseGhost(card: HTMLElement): HTMLElement {
  const r = card.getBoundingClientRect()
  const ghost = card.cloneNode(true) as HTMLElement
  ghost.classList.add(styles.ghost)
  ghost.setAttribute('data-ghost', '')
  ghost.removeAttribute('data-testid')
  ghost.setAttribute('aria-hidden', 'true')
  ghost.style.width = `${r.width}px`
  ghost.style.left = `${r.left}px`
  ghost.style.top = `${r.top}px`
  document.body.appendChild(ghost)
  return ghost
}
