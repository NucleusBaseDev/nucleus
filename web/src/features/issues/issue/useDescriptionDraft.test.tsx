// @vitest-environment jsdom
import { act, cleanup, renderHook } from '@testing-library/react'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import type { Doc } from '../../../editor/schema/model'
import { AUTOSAVE_MS } from '../../../ui/useSaveOnLeave'
import { useDescriptionDraft } from './useDescriptionDraft'

const issues = vi.hoisted(() => ({
  staleOf: vi.fn(), incomingOf: vi.fn(), keptNoticeOf: vi.fn(),
  registerEditorSnapshot: vi.fn(() => () => {}),
  updateDescription: vi.fn(), updateStaleDescription: vi.fn(),
  adoptIncoming: vi.fn(() => true), protectPending: vi.fn(() => true), keepStale: vi.fn(() => true), reloadStale: vi.fn(),
}))
vi.mock('../../../data/issuesHooks', () => ({ useIssues: () => issues, useIssuesVersion: () => 0, useIssueDetail: () => ({}) }))

const text = { schemaVersion: 1, content: [] } as unknown as Doc
const draft = (editing = true) => {
  const flushRef = { current: () => {} }
  const view = renderHook((p: { editing: boolean }) => useDescriptionDraft({ orgId: 'org', issueId: 'i1', editing: p.editing, flushRef }), { initialProps: { editing } })
  return { ...view, flushRef }
}

beforeEach(() => vi.useFakeTimers())
afterEach(() => {
  cleanup()
  vi.useRealTimers()
  vi.clearAllMocks()
  issues.staleOf.mockReset()
  issues.incomingOf.mockReset()
})

it('saves once after a pause in typing', () => {
  const { result } = draft()
  act(() => result.current.onChange(() => text))
  act(() => vi.advanceTimersByTime(AUTOSAVE_MS - 1))
  act(() => result.current.onChange(() => text))
  act(() => vi.advanceTimersByTime(AUTOSAVE_MS - 1))
  expect(issues.updateDescription).not.toHaveBeenCalled()
  expect(result.current.dirty).toBe(true)
  act(() => vi.advanceTimersByTime(1))
  expect(issues.updateDescription).toHaveBeenCalledExactlyOnceWith('org', 'i1', text, { keepalive: false })
  expect(result.current.dirty).toBe(false)
})

it('saves at once when asked through the ref, and when it goes away', () => {
  const { result, flushRef, unmount } = draft()
  act(() => result.current.onChange(() => text))
  act(() => flushRef.current())
  expect(issues.updateDescription).toHaveBeenCalledOnce()
  act(() => result.current.onChange(() => text))
  unmount()
  expect(issues.updateDescription).toHaveBeenCalledTimes(2)
})

it('puts edits into the held draft while a newer version waits', () => {
  issues.staleOf.mockReturnValue({ local: text })
  const { result } = draft()
  act(() => result.current.onChange(() => text))
  act(() => vi.runAllTimers())
  expect(issues.updateStaleDescription).toHaveBeenCalledExactlyOnceWith('org', 'i1', text)
  expect(issues.updateDescription).not.toHaveBeenCalled()
})

it('takes a change from elsewhere in read mode, and only once editing ends in edit mode', () => {
  issues.incomingOf.mockReturnValue({})
  const { result, rerender } = draft(true)
  expect(issues.adoptIncoming).not.toHaveBeenCalled()
  expect(result.current.editorKey).toBe(0)
  rerender({ editing: false })
  expect(issues.adoptIncoming).toHaveBeenCalledOnce()
  expect(result.current.editorKey).toBe(1)
})
