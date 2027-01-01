import { describe, expect, it, vi } from 'vitest'
import * as client from './client'
import { getToday, openToday } from './today'

describe('Today pages', () => {
  it('keeps the groups of the first page, since the later ones have none', async () => {
    const page = { today: '2026-12-12', timeZone: 'UTC', utcFallback: false, doneToday: 0, rolloverInMs: 30_000, dueCount: 2 }
    const groups = { needsYou: { count: 1, items: [] }, agentsAtWork: { count: 2, items: [] }, changed: { since: '2026-12-11T00:00:00Z', count: 3, partial: false, items: [] } }
    const get = vi.spyOn(client, 'getJSON')
      .mockResolvedValueOnce({ ...page, ...groups, items: ['a'], nextCursor: 'next' })
      .mockResolvedValueOnce({ ...page, needsYou: null, agentsAtWork: null, changed: null, items: ['b'] })
    try {
      expect(await getToday('org', '')).toMatchObject({ ...groups, items: ['a', 'b'] })
    } finally {
      get.mockRestore()
    }
  })
})

describe('more of a group', () => {
  const page = { today: '2026-12-12', timeZone: 'UTC', utcFallback: false, doneToday: 0, rolloverInMs: 30_000, dueCount: 0, items: [] }
  const part = (ids: string[], nextCursor?: string) => ({ ...page, needsYou: { count: 3, items: ids.map((id) => ({ issue: { id } })), nextCursor } })

  it('reads as many pages of a group as were asked for, and an issue that moved between two once', async () => {
    const get = vi.spyOn(client, 'getJSON').mockResolvedValueOnce(part(['a', 'b'], 'one')).mockResolvedValueOnce(part(['b', 'c'], 'two'))
    try {
      const read = await getToday('org', 'w', undefined, () => ({ needsYou: 2 }))
      expect(read.needsYou).toMatchObject({ count: 3, nextCursor: 'two', items: [{ issue: { id: 'a' } }, { issue: { id: 'b' } }, { issue: { id: 'c' } }] })
      expect(read.pages).toEqual({ needsYou: 2 })
      expect(get.mock.calls.map(([url]) => url)).toEqual(['/api/v1/o/org/today?workspaceId=w', '/api/v1/o/org/today?workspaceId=w&cursor=one'])
    } finally {
      get.mockRestore()
    }
  })
})

describe('openToday', () => {
  it('names the workspace, or none for all of them, and drops a failure', async () => {
    const send = vi.spyOn(client, 'command').mockRejectedValue(new Error('offline'))
    try {
      await openToday('org', 'workspace')
      await openToday('org', '')
      expect(send.mock.calls).toEqual([['issues.OpenToday', { orgId: 'org', workspaceId: 'workspace' }], ['issues.OpenToday', { orgId: 'org' }]])
    } finally {
      send.mockRestore()
    }
  })
})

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
