// @vitest-environment jsdom
import { cleanup, fireEvent, renderHook } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { useVersioning } from './useVersioning'

const history = vi.hoisted(() => ({ saveVersion: vi.fn(async () => ({ version: { number: 1 }, details: {} })) }))
vi.mock('../../data/historyHooks', () => ({ useHistory: () => history }))

afterEach(() => {
  cleanup()
  vi.clearAllMocks()
})

const opts = (readOnly: boolean) => ({ orgId: 'o', kind: 'issue' as const, itemId: 'i', flush: vi.fn(), revision: () => 1, readOnly })

it('⌘S saves a version for an editor', () => {
  renderHook(() => useVersioning(opts(false)))
  const e = new KeyboardEvent('keydown', { key: 's', metaKey: true, cancelable: true })
  document.dispatchEvent(e)
  expect(e.defaultPrevented).toBe(true)
  expect(history.saveVersion).toHaveBeenCalledOnce()
})

it('⌘S saves nothing for a read-only user, and the browser dialog stays closed', () => {
  const { result } = renderHook(() => useVersioning(opts(true)))
  expect(result.current.readOnly).toBe(true)
  const e = new KeyboardEvent('keydown', { key: 's', ctrlKey: true, cancelable: true })
  document.dispatchEvent(e)
  fireEvent.keyDown(document, { key: 's', metaKey: true })
  expect(e.defaultPrevented).toBe(true)
  expect(history.saveVersion).not.toHaveBeenCalled()
})
