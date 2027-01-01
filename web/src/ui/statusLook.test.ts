import { expect, it } from 'vitest'
import type { StatusJSON } from '../data/client'
import { statusLook } from './statusLook'

const status = (id: string, category: StatusJSON['category'], rank: string, waitsForPerson = false): StatusJSON => ({ id, name: id, category, rank, waitsForPerson, projectId: 'p' })
const progress = status('progress', 'started', 'a')
const review = status('review', 'started', 'b')
const check = status('check', 'started', 'c', true)
// Not in order, as a project may hold them.
const all = [status('done', 'done', 'a'), check, review, progress, status('todo', 'unstarted', 'z')]

it('tells the first started status from the later ones, by the order people gave them', () => {
  expect(statusLook(progress, all)).toEqual({ category: 'started' })
  expect(statusLook(review, all)).toEqual({ category: 'started', shape: 'later' })
})

it('marks a status that waits for a person, whatever its place and category', () => {
  expect(statusLook(check, all)).toEqual({ category: 'started', shape: 'waits' })
  expect(statusLook({ category: 'unstarted', waitsForPerson: true })).toEqual({ category: 'unstarted', shape: 'waits' })
})

it('goes by the category where the project’s statuses are not known', () => {
  expect(statusLook({ id: 'review', category: 'started' })).toEqual({ category: 'started' })
  expect(statusLook({ id: 'done', category: 'done' }, all)).toEqual({ category: 'done' })
})
