// @vitest-environment jsdom
import { act, cleanup, renderHook } from '@testing-library/react'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import type { Doc } from '../../../editor/schema/model'
import { AUTOSAVE_MS } from '../../../ui/useSaveOnLeave'
import { usePageChanges } from './usePageChanges'
import { usePageDraft } from './usePageDraft'

const kb = vi.hoisted(() => ({
  queue: { protectTarget: vi.fn(() => true), storageFailed: false },
  staleOf: vi.fn(), incomingOf: vi.fn(), keptNoticeOf: vi.fn(),
  registerEditorSnapshot: vi.fn(() => () => {}),
  updateContent: vi.fn(), updateStaleContent: vi.fn(),
  adoptIncoming: vi.fn(() => true), keepStale: vi.fn(() => true), reloadStale: vi.fn(),
}))
vi.mock('../../../data/kbHooks', () => ({ useKb: () => kb }))

const text = { schemaVersion: 1, content: [] } as unknown as Doc
const open = (editing = true) =>
  renderHook((p: { editing: boolean }) => {
    const draft = usePageDraft('org', 'p1')
    return { draft, ...usePageChanges({ orgId: 'org', pageId: 'p1', draft, editing: p.editing }) }
  }, { initialProps: { editing } })

beforeEach(() => vi.useFakeTimers())
afterEach(() => {
  cleanup()
  vi.useRealTimers()
  vi.clearAllMocks()
  kb.staleOf.mockReset()
  kb.incomingOf.mockReset()
})

it('saves once after a pause in typing, and at once when it goes away', () => {
  const { result, unmount } = open()
  act(() => result.current.draft.onChange(() => text))
  act(() => vi.advanceTimersByTime(AUTOSAVE_MS - 1))
  act(() => result.current.draft.onChange(() => text))
  act(() => vi.advanceTimersByTime(AUTOSAVE_MS - 1))
  expect(kb.updateContent).not.toHaveBeenCalled()
  expect(result.current.draft.dirty).toBe(true)
  act(() => vi.advanceTimersByTime(1))
  expect(kb.updateContent).toHaveBeenCalledExactlyOnceWith('org', 'p1', text, { keepalive: false })
  expect(result.current.draft.dirty).toBe(false)
  act(() => result.current.draft.onChange(() => text))
  unmount()
  expect(kb.updateContent).toHaveBeenCalledTimes(2)
})

it('puts edits into the held draft while a newer version waits, and forgets them on Reload', () => {
  kb.staleOf.mockReturnValue({ local: text, clean: true })
  const { result } = open()
  act(() => result.current.draft.onChange(() => text))
  act(() => vi.runAllTimers())
  expect(kb.updateStaleContent).toHaveBeenCalledExactlyOnceWith('org', 'p1', text)
  expect(kb.updateContent).not.toHaveBeenCalled()
  expect(result.current.draft.typed()).toBe(text)
  act(() => result.current.reload.request())
  expect(kb.reloadStale).toHaveBeenCalledOnce()
  expect(result.current.draft.typed()).toBeUndefined()
  expect(result.current.draft.editorKey).toBe(1)
})

it('takes a change from elsewhere in read mode, and only once editing ends in edit mode', () => {
  kb.incomingOf.mockReturnValue({})
  const { result, rerender } = open(true)
  expect(kb.adoptIncoming).not.toHaveBeenCalled()
  expect(result.current.draft.editorKey).toBe(0)
  rerender({ editing: false })
  expect(kb.adoptIncoming).toHaveBeenCalledOnce()
  expect(result.current.draft.editorKey).toBe(1)
})
