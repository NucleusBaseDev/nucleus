import { afterEach, expect, it, vi } from 'vitest'
import { lastWorkspace, rememberWorkspace } from './lastWorkspace'

afterEach(() => {
  vi.restoreAllMocks()
  localStorage.clear()
})

it('keeps the last workspace per user and organization', () => {
  rememberWorkspace('vipin', 'studio', 'w1')
  rememberWorkspace('vipin', 'studio', 'w2')
  rememberWorkspace('arjun', 'studio', 'w3')
  expect(lastWorkspace('vipin', 'studio')).toBe('w2')
  expect(lastWorkspace('arjun', 'studio')).toBe('w3')
  expect(lastWorkspace('vipin', 'client')).toBeUndefined()
})

it('goes on without one when the browser refuses its storage', () => {
  vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => { throw new Error('refused') })
  vi.spyOn(Storage.prototype, 'getItem').mockImplementation(() => { throw new Error('refused') })
  rememberWorkspace('vipin', 'studio', 'w1')
  expect(lastWorkspace('vipin', 'studio')).toBeUndefined()
})
