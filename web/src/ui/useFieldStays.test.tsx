import { cleanup, renderHook } from '@testing-library/react'
import { afterEach, expect, it } from 'vitest'
import { useFieldStays } from './useFieldStays'

afterEach(cleanup)

const start = (phone: boolean, typed: boolean) => renderHook(({ phone, typed }) => useFieldStays(phone, typed), { initialProps: { phone, typed } })

it('leaves the field out on the phone, also with text from before', () => {
  expect(start(true, false).result.current).toBe(false)
  expect(start(true, true).result.current).toBe(false)
})

it('keeps a field that holds text when the phone layout comes, also once it is empty', () => {
  const { result, rerender } = start(false, true)
  expect(result.current).toBe(true)
  rerender({ phone: true, typed: true })
  expect(result.current).toBe(true)
  rerender({ phone: true, typed: false })
  expect(result.current).toBe(true)
  rerender({ phone: false, typed: false })
  rerender({ phone: true, typed: false })
  expect(result.current).toBe(false)
})
