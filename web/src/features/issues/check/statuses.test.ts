import { expect, it } from 'vitest'
import type { StatusJSON } from '../../../data/client'
import type { TodayIssue } from '../../../data/todayGroups'
import { nextToCheck } from './nextToCheck'
import { acceptedStatus, sentBackStatus, waitsForPerson } from './statuses'

const status = (name: string, category: string, waits = false) => ({ id: name, name, category, waitsForPerson: waits }) as StatusJSON

it('accepts to the first done status, and sends back to the first one that is not started', () => {
  const all = [status('Backlog', 'backlog'), status('Asked', 'unstarted', true), status('Todo', 'unstarted'), status('Ready', 'unstarted'), status('To check', 'started', true), status('Done', 'done'), status('Deployed', 'done')]
  expect(acceptedStatus(all)?.name).toBe('Done')
  expect(sentBackStatus(all)?.name).toBe('Todo')
  const without = (...names: string[]) => all.filter((s) => !names.includes(s.name))
  expect(sentBackStatus(without('Todo', 'Ready'))?.name).toBe('Backlog')
  expect(sentBackStatus([...without('Todo', 'Ready', 'Backlog'), status('In progress', 'started')])?.name).toBe('In progress')
  expect(sentBackStatus([status('To check', 'started', true), status('Done', 'done')])).toBeUndefined()
  expect(acceptedStatus([status('Todo', 'unstarted')])).toBeUndefined()
})

it('a done status waits for nobody', () => {
  expect(waitsForPerson(status('To check', 'started', true))).toBe(true)
  expect(waitsForPerson(status('Done', 'done', true))).toBe(false)
  expect(waitsForPerson(status('Review', 'started'))).toBe(false)
  expect(waitsForPerson(undefined)).toBe(false)
})

it('the next one to check is the one after it, else the first left', () => {
  const item = (id: string, more: object = {}) => ({ issue: { id, key: id, ...more } }) as TodayIssue
  const items = [item('A'), item('B'), item('C', { key: null, pending: true }), item('D')]
  expect(nextToCheck(items, 'A')?.id).toBe('B')
  expect(nextToCheck(items, 'B')?.id).toBe('D')
  expect(nextToCheck(items, 'D')?.id).toBe('A')
  expect(nextToCheck(items, 'elsewhere')?.id).toBe('A')
  expect(nextToCheck([item('A')], 'A')).toBeUndefined()
})
