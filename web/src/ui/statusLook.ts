import type { StatusCategory, StatusJSON } from '../data/client'
import { orderStatuses } from '../data/issues'

/** What a status icon draws: the category's shape, or one of the two that single a status out. */
export type StatusLook = { category: StatusCategory; shape?: 'later' | 'waits' }

/**
 * How a status looks (DESIGN, Status): `waits` when it waits for a person, such
 * as To check; `later` for a started status after the project's first, such as
 * Review. Without `statuses`, the project's, a later one looks like the first.
 */
export function statusLook(status: { id?: string; category: StatusCategory; waitsForPerson?: boolean }, statuses?: StatusJSON[] | null): StatusLook {
  const { id, category, waitsForPerson } = status
  if (waitsForPerson) return { category, shape: 'waits' }
  if (category !== 'started') return { category }
  const started = orderStatuses((statuses ?? []).filter((s) => s.category === 'started'))
  return started.findIndex((s) => s.id === id) > 0 ? { category, shape: 'later' } : { category }
}
