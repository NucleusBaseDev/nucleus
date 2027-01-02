import type { StatusCategory } from '../../data/client'

/** What a status is for, in the words of Settings. */
export const KIND_NAME: Record<StatusCategory, string> = { backlog: 'Backlog', unstarted: 'Not started', started: 'Started', done: 'Done' }

/** In the order a list of statuses has. */
export const KINDS = (['backlog', 'unstarted', 'started', 'done'] as const).map((value) => ({ value, label: KIND_NAME[value] }))

/** Why a status stays: a project needs one to start with and one to end with. */
export function statusStays(status: { category: StatusCategory }, all: readonly { category: StatusCategory }[]): string | undefined {
  if (all.length === 1) return 'The only status'
  return status.category === 'done' && all.filter((s) => s.category === 'done').length === 1 ? 'The only Done status' : undefined
}
