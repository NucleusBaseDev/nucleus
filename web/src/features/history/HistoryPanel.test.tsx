import { QueryClient, QueryClientProvider, focusManager } from '@tanstack/react-query'
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react'
import { useState } from 'react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import * as client from '../../data/client'
import { HistoryData } from '../../data/history'
import { MemoryOutbox } from '../../data/outbox'
import { CommandQueue } from '../../data/queue'
import { HistoryPanel } from './HistoryPanel'
import type { Versioning } from './useVersioning'

const fixture = vi.hoisted(() => ({ history: undefined as HistoryData | undefined }))
vi.mock('../../data/kb', () => ({ kbFor: () => ({ history: fixture.history }) }))

afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
  vi.useRealTimers()
  focusManager.setFocused(undefined)
})

function Panel() {
  const [previewId, preview] = useState<string | null>(null)
  const v = { previewId, preview, restoring: false, toggle: vi.fn(), restore: vi.fn() } as unknown as Versioning
  return <HistoryPanel orgId="org" kind="page" itemId="page" v={v} />
}

describe('history polling', () => {
  it('refreshes external versions while retaining the selected preview', async () => {
    vi.useFakeTimers()
    focusManager.setFocused(true)
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    const queue = new CommandQueue({ transport: async () => ({}), outbox: new MemoryOutbox(), tabId: 't' })
    fixture.history = new HistoryData(qc, queue, { kept: () => {}, restored: () => {} })
    const version = (id: string, number: number) => ({
      id, number, itemKind: 'page' as const, itemId: 'page', kind: 'agent' as const,
      authorLabel: 'Agent', revision: number, contentRevision: number, createdAt: '2026-12-01T00:00:00Z',
    })
    let externalWrite = false
    const read = vi.spyOn(client, 'getVersions').mockImplementation(async (_org, _kind, _id, cursor) => (
      cursor === 'older'
        ? { versions: [version('v1', 1)] }
        : cursor === 'middle'
          ? { versions: [version('v2', 2)], nextCursor: 'older' }
          : { versions: externalWrite ? [version('v4', 4), version('v3', 3)] : [version('v2', 2)], nextCursor: externalWrite ? 'middle' : 'older' }
    ))
    render(<QueryClientProvider client={qc}><Panel /></QueryClientProvider>)
    await act(async () => { await vi.advanceTimersByTimeAsync(10) })
    fireEvent.click(screen.getByRole('button', { name: 'Show older' }))
    await act(async () => { await vi.advanceTimersByTimeAsync(10) })
    const older = screen.getAllByTestId('history-row')[1]
    fireEvent.click(older)
    expect(older.getAttribute('aria-pressed')).toBe('true')
    expect(read).toHaveBeenCalledTimes(3)

    await act(async () => { await vi.advanceTimersByTimeAsync(20_000) })
    expect(read).toHaveBeenCalledTimes(5)

    externalWrite = true
    await act(async () => { await vi.advanceTimersByTimeAsync(10_100) })
    const rows = screen.getAllByTestId('history-row')
    expect(rows).toHaveLength(4)
    expect(rows[0].textContent).toContain('v4')
    expect(rows[3].textContent).toContain('v1')
    expect(rows[3].getAttribute('aria-pressed')).toBe('true')
    expect(screen.getByTestId('history-restore').textContent).toContain('version 1')
    expect(read).toHaveBeenCalledTimes(8)
    qc.clear()
  })
})
