// @vitest-environment jsdom
import { cleanup, renderHook } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { useEditMode } from './useEditMode'

vi.mock('../../ui/shortcuts', () => ({ holdPanelShortcuts: () => () => {}, popoverOpen: () => false, fieldOf: () => null }))
vi.mock('../../ui/commands/registry', () => ({ useCommands: () => {} }))

afterEach(cleanup)

it('waits for an undecided start, then opens in edit mode once access allows it', () => {
  const { result, rerender } = renderHook(({ initial }: { initial?: boolean }) => useEditMode({ initial, onLeave: () => {} }), {
    initialProps: { initial: undefined as boolean | undefined },
  })
  expect(result.current.editing).toBe(false)
  rerender({ initial: true })
  expect(result.current.editing).toBe(true)
})

it('stays read-only when the decision is no, and decides only once', () => {
  const { result, rerender } = renderHook(({ initial }: { initial?: boolean }) => useEditMode({ initial, onLeave: () => {} }), {
    initialProps: { initial: undefined as boolean | undefined },
  })
  rerender({ initial: false })
  expect(result.current.editing).toBe(false)
  rerender({ initial: true })
  expect(result.current.editing).toBe(false)
})

it('leaves edit mode, saving, when the role no longer allows editing', () => {
  const onLeave = vi.fn()
  const { result, rerender } = renderHook(({ allowed }: { allowed: boolean }) => useEditMode({ initial: true, allowed, onLeave }), {
    initialProps: { allowed: true },
  })
  expect(result.current.editing).toBe(true)
  rerender({ allowed: false })
  expect(result.current.editing).toBe(false)
  expect(onLeave).toHaveBeenCalledOnce()
})
