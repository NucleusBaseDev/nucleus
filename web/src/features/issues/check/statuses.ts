import type { StatusJSON } from '../../../data/client'

// Which status an issue that waits for a person goes to. `statuses` are in the
// project's order.

/** Whether an issue in this status waits for a person. A done one never does. */
export const waitsForPerson = (status: StatusJSON | undefined): status is StatusJSON => !!status?.waitsForPerson && status.category !== 'done'

/** Where Accept moves it: the project's first done status. A later one, such as Deployed, is for somebody else. */
export const acceptedStatus = (statuses: StatusJSON[]) => statuses.find((s) => s.category === 'done')

/** Where Send back moves it: the first status that isn't started yet, else the backlog, else the first one in which it can be worked on. */
export function sentBackStatus(statuses: StatusJSON[]): StatusJSON | undefined {
  const open = statuses.filter((s) => s.category !== 'done' && !s.waitsForPerson)
  return open.find((s) => s.category === 'unstarted') ?? open.find((s) => s.category === 'backlog') ?? open[0]
}
