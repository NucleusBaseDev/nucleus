import { act, cleanup, renderHook } from '@testing-library/react'
import { afterEach, expect, it } from 'vitest'
import { useFoldedFields, type Folds } from './useFoldedFields'

afterEach(cleanup)

type Props = { filled: string[]; picking?: string | null; canEdit?: boolean }
const renderFields = (first: Props, folds: Folds = { memory: { open: false, kept: [] }, remember: () => {} }) => {
  const view = renderHook(({ filled, picking = null, canEdit = true }: Props) =>
    useFoldedFields(['priority', 'labels', 'due'].map((id) => ({ id, filled: filled.includes(id), stays: id === 'priority' })), picking, canEdit, folds), { initialProps: first })
  const ids = (list: { id: string }[]) => list.map((f) => f.id)
  return { ...view, now: () => ({ shown: ids(view.result.current.shown), folded: ids(view.result.current.folded), open: view.result.current.open }) }
}

it('folds what is empty, but for the fields that always show', () => {
  const { now, result } = renderFields({ filled: ['due'] })
  expect(now()).toEqual({ shown: ['priority', 'due'], folded: ['labels'], open: false })
  act(() => result.current.toggle())
  expect(now().open).toBe(true)
})

it('opens for the picker of a folded field, which leaves the fold once the picker closes', () => {
  const { now, rerender } = renderFields({ filled: [] })
  rerender({ filled: [], picking: 'labels' })
  expect(now()).toEqual({ shown: ['priority'], folded: ['labels', 'due'], open: true })
  rerender({ filled: ['labels'], picking: 'labels' })
  expect(now().folded).toEqual(['labels', 'due'])
  rerender({ filled: ['labels'] })
  expect(now()).toEqual({ shown: ['priority', 'labels'], folded: ['due'], open: true })
})

it('keeps a field that is cleared where it is', () => {
  const { now, rerender } = renderFields({ filled: ['due'] })
  rerender({ filled: [] })
  expect(now()).toEqual({ shown: ['priority', 'due'], folded: ['labels'], open: false })
})

it('remembers both while the fields are off the screen', () => {
  const folds: Folds = { memory: { open: false, kept: [] }, remember: (now) => { folds.memory = now } }
  const first = renderFields({ filled: ['due'] }, folds)
  act(() => first.result.current.toggle())
  first.rerender({ filled: [] })
  first.unmount()
  expect(renderFields({ filled: [] }, folds).now()).toEqual({ shown: ['priority', 'due'], folded: ['labels'], open: true })
})

it('shows no empty fields to who may only read', () => {
  const { now, rerender } = renderFields({ filled: ['due'], canEdit: false })
  expect(now()).toEqual({ shown: ['priority', 'due'], folded: [], open: false })
  rerender({ filled: [], canEdit: false })
  expect(now()).toEqual({ shown: ['priority'], folded: [], open: false })
})
