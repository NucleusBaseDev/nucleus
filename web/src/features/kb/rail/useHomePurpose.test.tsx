// @vitest-environment jsdom
import { act, renderHook } from '@testing-library/react'
import { beforeEach, expect, it, vi } from 'vitest'
import type { KbEvent } from '../../../data/kb'
import type { TreeModel } from '../../../data/kbHooks'
import { useHomePurpose } from './useHomePurpose'

const kb = vi.hoisted(() => ({ listener: (() => {}) as (e: unknown) => void, onEvent: (l: (e: unknown) => void) => { kb.listener = l; return () => {} }, failedFor: vi.fn(), setFolderPurpose: vi.fn(), retry: vi.fn(), discard: vi.fn() }))
vi.mock('../../../data/kbHooks', () => ({ useKb: () => kb, useKbVersion: () => 0 }))

const home = (id: string) => ({ homeId: id, folders: new Map([[id, { purpose: `About ${id}` }]]) }) as unknown as TreeModel
const refuse = (id: string) => act(() => kb.listener({ kind: 'rejected', orgId: 'org', id, name: 'Home', message: 'Too long.', create: false } satisfies KbEvent))
const open = () => renderHook((p: { model: TreeModel | undefined }) => useHomePurpose('org', p.model), { initialProps: { model: home('h1') as TreeModel | undefined } })

beforeEach(() => vi.clearAllMocks())

it('keeps a refusal with the Home it is about, until dismissed', () => {
  const { result, rerender } = open()
  refuse('another-folder')
  expect(result.current.error).toBeNull()
  refuse('h1')
  expect(result.current).toMatchObject({ purpose: 'About h1', error: 'Too long.' })
  rerender({ model: home('h2') })
  expect(result.current).toMatchObject({ purpose: 'About h2', error: null })
  rerender({ model: home('h1') })
  act(() => result.current.dismiss())
  expect(result.current.error).toBeNull()
})

it('offers a change that could not be sent again, and forgets the refusal with it', () => {
  kb.failedFor.mockReturnValue({ commandId: 'c1' })
  const { result } = open()
  refuse('h1')
  act(() => result.current.failed?.retry())
  expect(kb.retry).toHaveBeenCalledExactlyOnceWith('c1')
  expect(result.current.error).toBeNull()
  act(() => result.current.failed?.discard())
  expect(kb.discard).toHaveBeenCalledExactlyOnceWith('c1')
})
