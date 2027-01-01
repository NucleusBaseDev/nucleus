import { afterEach, describe, expect, it, vi } from 'vitest'
import { QueryClient } from '@tanstack/react-query'
import type { IssueTitleJSON, PageSummaryJSON } from './client'
import { KbData } from './kb'
import { filterIssues, filterPages } from './links'
import { MemoryOutbox } from './outbox'
import { readRecent, recentFirst, recordOpened } from './recents'

afterEach(() => {
  vi.restoreAllMocks()
  localStorage.clear()
})

const page = (id: string, name: string): PageSummaryJSON => ({ id, name, path: 'Home', workspaceId: 'ws', folderId: 'f' })
const issue = (id: string, key: string, title: string, statusCategory: IssueTitleJSON['statusCategory'] = 'unstarted'): IssueTitleJSON => ({ id, key, title, statusCategory, statusName: 'Todo', projectId: 'p' })

describe('recently opened items', () => {
  it('come latest first, once each, and at most ten', () => {
    for (let i = 0; i < 12; i++) recordOpened('org', 'page', `p${i}`)
    recordOpened('org', 'page', 'p5')
    expect(readRecent('org', 'page')).toEqual(['p5', 'p11', 'p10', 'p9', 'p8', 'p7', 'p6', 'p4', 'p3', 'p2'])
  })

  it('are kept apart per organization and kind', () => {
    recordOpened('org', 'page', 'p')
    expect(readRecent('other', 'page')).toEqual([])
    expect(readRecent('org', 'issue')).toEqual([])
  })

  it('are forgotten at sign-out, and nothing else is', async () => {
    localStorage.setItem('nucleus.other', 'kept')
    recordOpened('org', 'page', 'p')
    recordOpened('other', 'issue', 'i')
    await new KbData(new QueryClient(), { outbox: new MemoryOutbox(), locks: null }).clear('user')
    expect(readRecent('org', 'page')).toEqual([])
    expect(readRecent('other', 'issue')).toEqual([])
    expect(localStorage.getItem('nucleus.other')).toBe('kept')
  })

  it('are none when the browser refuses its storage or holds something else', () => {
    localStorage.setItem('nucleus.recent.org.page', '{broken')
    expect(readRecent('org', 'page')).toEqual([])
    localStorage.setItem('nucleus.recent.org.page', '{"a":1}')
    expect(readRecent('org', 'page')).toEqual([])
    vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => {
      throw new Error('quota')
    })
    vi.spyOn(Storage.prototype, 'getItem').mockImplementation(() => {
      throw new Error('denied')
    })
    expect(() => recordOpened('org', 'page', 'p')).not.toThrow()
    expect(readRecent('org', 'page')).toEqual([])
  })
})

describe('recentFirst', () => {
  const pages = [page('a', 'Alpha notes'), page('b', 'Beta notes'), page('c', 'Notes'), page('d', 'Delta')]
  const names = (recent: string[], query: string) => recentFirst(pages, recent, query, filterPages, (p) => p.name).map((p) => p.name)

  it('puts recent items first and the others in their usual order', () => {
    expect(names(['d', 'b'], '')).toEqual(['Delta', 'Beta notes', 'Alpha notes', 'Notes'])
  })

  it('puts recent matches before better ones, and leaves out recent items that do not match', () => {
    expect(names(['d', 'b'], 'note')).toEqual(['Beta notes', 'Notes', 'Alpha notes'])
  })

  it('puts a name or key typed in full before recent items', () => {
    expect(names(['b'], 'Notes ')).toEqual(['Notes', 'Beta notes', 'Alpha notes'])
    const issues = [issue('1', 'WEB-1', 'Paint'), issue('12', 'WEB-12', 'Sand')]
    expect(recentFirst(issues, ['12'], 'web-1', filterIssues, (i) => i.key).map((i) => i.key)).toEqual(['WEB-1', 'WEB-12'])
  })

  it('finds a done issue by its full key among more open matches than the list holds', () => {
    const open = Array.from({ length: 60 }, (_, i) => issue(`o${i}`, `WEB-1${String(i).padStart(2, '0')}`, 'Open'))
    const all = [...open, issue('1', 'WEB-1', 'Paint', 'done')]
    expect(recentFirst(all, [], 'web-1', filterIssues, (i) => i.key)[0].key).toBe('WEB-1')
  })

  it('never shows a recent item that is not in the index', () => {
    expect(names(['gone', 'c'], 'notes')[0]).toBe('Notes')
    expect(names(['gone'], '')).toHaveLength(4)
  })

  it('finds issues by key and title, a recent done one first', () => {
    const issues = [issue('1', 'WEB-1', 'Paint', 'done'), issue('2', 'WEB-2', 'Paint again'), issue('3', 'WEB-3', 'Sand')]
    const keys = (query: string) => recentFirst(issues, ['1'], query, filterIssues, (i) => i.key).map((i) => i.key)
    expect(keys('paint')).toEqual(['WEB-1', 'WEB-2'])
    expect(keys('web-3')).toEqual(['WEB-3'])
  })

  it('finds a recent item that the limit of the usual list leaves out', () => {
    const many = Array.from({ length: 80 }, (_, i) => page(`p${i}`, `Page ${String(i).padStart(2, '0')}`))
    expect(recentFirst(many, ['p79'], 'page', filterPages, (p) => p.name)[0].id).toBe('p79')
  })
})
