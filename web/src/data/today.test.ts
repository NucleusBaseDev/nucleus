import { describe, expect, it, vi } from 'vitest'
import * as client from './client'
import { getToday } from './today'

describe('Today rollover', () => {
  it('refreshes immediately if a response arrives after the server rollover', async () => {
    const clock = vi.spyOn(performance, 'now').mockReturnValueOnce(100).mockReturnValueOnce(45_100)
    const get = vi.spyOn(client, 'getJSON').mockResolvedValue({ today: '2026-12-12', timeZone: 'UTC', utcFallback: false, doneToday: 0, rolloverInMs: 30_000, items: [] })
    try {
      expect((await getToday('org', 'workspace')).rolloverInMs).toBe(1)
    } finally {
      clock.mockRestore()
      get.mockRestore()
    }
  })
})
