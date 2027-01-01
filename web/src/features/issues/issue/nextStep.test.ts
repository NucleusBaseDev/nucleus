import { describe, expect, it } from 'vitest'
import type { StatusCategory, StatusJSON } from '../../../data/client'
import { nextStep } from './nextStep'

type Given = [name: string, category: StatusCategory, waits?: 'waits']
type Words = string | undefined

/** Each project's statuses in its order, and what the button says in each. */
const projects: Record<string, [Given, Words][]> = {
  'the default statuses': [
    [['Backlog', 'backlog'], 'Move to Todo'],
    [['Todo', 'unstarted'], 'Start'],
    [['In progress', 'started'], 'Move to Review'],
    [['Review', 'started'], 'Move to Done'],
    [['Done', 'done'], undefined],
  ],
  'one that waits for a person, and two done ones': [
    [['Backlog', 'backlog'], 'Move to Todo'],
    [['Todo', 'unstarted'], 'Start'],
    [['In progress', 'started'], 'Move to Review'],
    [['Review', 'started'], 'Ready to check'],
    [['To check', 'started', 'waits'], undefined],
    [['Done', 'done'], undefined],
    [['Deployed', 'done'], undefined],
  ],
  'statuses of its own': [
    [['Ideas', 'backlog'], 'Move to Someday'],
    [['Someday', 'backlog'], 'Move to Ready'],
    [['Ready', 'unstarted'], 'Ready to check'],
    [['Asked', 'unstarted', 'waits'], undefined],
    [['Planned', 'unstarted'], 'Start'],
    [['Building', 'started'], 'Move to Shipped'],
    [['Shipped', 'done'], undefined],
  ],
  'no status before work begins': [
    [['Ideas', 'backlog'], 'Start'],
    [['Building', 'started'], 'Move to Shipped'],
    [['Shipped', 'done', 'waits'], undefined],
  ],
  'work that goes straight to a check': [
    [['Todo', 'unstarted'], 'Ready to check'],
    [['To check', 'started', 'waits'], undefined],
    [['Done', 'done'], undefined],
  ],
  'nothing after the last one': [
    [['Todo', 'unstarted'], 'Start'],
    [['Building', 'started'], undefined],
  ],
}

describe.each(Object.entries(projects))('the next step with %s', (_, rows) => {
  const statuses = rows.map(([[name, category, waits]], i): StatusJSON => ({ id: name, projectId: 'p', name, category, rank: `a${i}`, waitsForPerson: !!waits }))
  it.each(rows.map(([[name], words], i) => ({ name, words, after: rows[i + 1]?.[0][0] })))('$name: $words', ({ name, words, after }) => {
    // The server's order is not the project's.
    expect(nextStep(statuses.toReversed(), name)).toEqual(words && { to: statuses.find((s) => s.id === after), words })
  })
})

it('has none for a status the project no longer has', () => {
  expect(nextStep([{ id: 'todo', projectId: 'p', name: 'Todo', category: 'unstarted', rank: 'a', waitsForPerson: false }], 'gone')).toBeUndefined()
})
