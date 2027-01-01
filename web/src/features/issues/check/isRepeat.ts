import type { MouseEvent } from 'react'

/** The second press of a double click: it was not meant for what the first one put there, such as the next issue's Accept. */
export const isRepeat = (e: MouseEvent) => e.detail > 1
