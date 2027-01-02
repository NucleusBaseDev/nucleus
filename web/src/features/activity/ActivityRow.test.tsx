import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import type { ActivityEntryJSON } from '../../data/client'
import { ActivityRow } from './ActivityRow'

afterEach(() => {
  cleanup()
  vi.useRealTimers()
})

const entry = (id: string, at: Date): ActivityEntryJSON => ({
  id, commandId: id, command: 'issues.SetStatus', action: 'update', actorId: 'u', actorLabel: 'Ana', actorKind: 'user',
  itemKind: 'issue', itemId: 'i', itemName: 'Paint', itemKey: 'BLD-1', itemLive: false, changedFields: ['status'],
  canRevert: false, affected: [], createdAt: at.toISOString(), updatedAt: at.toISOString(),
})

it('gives a change of the day before its day, not only its time', () => {
  vi.useFakeTimers({ toFake: ['Date'], now: new Date(2026, 11, 31, 15) })
  const midnight = new Date(2026, 11, 31)
  render(<ActivityRow orgId="o" entries={[entry('b', new Date(+midnight + 5 * 60_000)), entry('a', new Date(+midnight - 10 * 60_000))]} />)
  fireEvent.click(screen.getByTestId('activity-show'))
  const [first, last] = [...screen.getByTestId('change-lines').querySelectorAll('time')].map((t) => t.firstChild?.textContent)
  expect(first).toMatch(/^Yesterday/)
  expect(last).toMatch(/^(12|0?0):05/)
})
