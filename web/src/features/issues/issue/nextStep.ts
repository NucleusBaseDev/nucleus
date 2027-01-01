import type { StatusJSON } from '../../../data/client'
import { orderStatuses } from '../../../data/issues'
import { waitsForPerson } from '../check/statuses'

export type Step = { to: StatusJSON; words: string }

function wordsFor(from: StatusJSON, to: StatusJSON) {
  const words = to.category === 'started' && from.category !== 'started' ? 'Start' : `Move to ${to.name}`
  return waitsForPerson(to) ? 'Ready to check' : words
}

/**
 * The status after the current one in the project's order, and what the button
 * that moves an issue there says. None after finished work, and none from a
 * status that waits for a person: Accept and Send back decide there.
 */
export function nextStep(statuses: StatusJSON[], current: string): Step | undefined {
  const ordered = orderStatuses(statuses)
  const at = ordered.findIndex((s) => s.id === current)
  const from = ordered[at]
  const to = ordered[at + 1]
  if (!from || !to || from.category === 'done' || waitsForPerson(from)) return undefined
  return { to, words: wordsFor(from, to) }
}
