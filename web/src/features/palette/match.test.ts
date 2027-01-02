import { expect, it } from 'vitest'
import type { TitlesJSON } from '../../data/client'
import type { BoundCommand } from '../../ui/commands/registry'
import { CATALOG } from '../../ui/commands/catalog'
import { matchCommands, matchTitles } from './match'

const issue = (key: string, title: string) => ({ id: key, key, title, statusCategory: 'unstarted' as const, statusName: 'Todo', projectId: 'p1' })
const page = (id: string, name: string) => ({ id, name, path: 'Docs / Guides', workspaceId: 'w1', folderId: 'f1' })
const index: TitlesJSON = {
  projects: [{ id: 'p1', name: 'Backend', keyPrefix: 'BEN', workspaceId: 'w1' }],
  issues: [issue('BEN-5', 'Tune the search engine'), issue('BEN-51', 'Search pages'), issue('BEN-52', 'Store shortcut setting')],
  pages: [page('a', 'Search handbook'), page('b', 'Release notes'), page('c', 'The research log')],
}

it('puts an exact issue key first, then keys it starts', () => {
  expect(matchTitles(index, 'ben-5').map((r) => r.key ?? r.title)).toEqual(['BEN-5', 'BEN-51', 'BEN-52'])
  expect(matchTitles(index, 'BEN-52')[0]).toMatchObject({ kind: 'issue', key: 'BEN-52', where: 'Backend' })
})

it('does not list every issue for a bare prefix', () => {
  expect(matchTitles(index, 'ben')).toEqual([])
})

it('ranks a title start above a word start above text inside a word, shorter first', () => {
  expect(matchTitles(index, 'search').map((r) => r.title)).toEqual(['Search pages', 'Search handbook', 'Tune the search engine', 'The research log'])
})

it('sorts equally good titles as the tree does', () => {
  const pages = [page('a', 'Sprint 10.2'), page('c', 'Sprint 2.10'), page('b', 'Sprint 2.10')]
  expect(matchTitles({ ...index, pages }, 'sprint').map((r) => r.id)).toEqual(['b', 'c', 'a'])
})

it('matches every word as a word start, in any order', () => {
  expect(matchTitles(index, 'engine tune').map((r) => r.title)).toEqual(['Tune the search engine'])
  expect(matchTitles(index, 'notes rel')[0]).toMatchObject({ kind: 'page', title: 'Release notes', where: 'Docs / Guides' })
})

it('answers nothing for an empty query or a missing index, and keeps to the limit', () => {
  expect(matchTitles(index, '  ')).toEqual([])
  expect(matchTitles(undefined, 'search')).toEqual([])
  expect(matchTitles(index, 'e', 2)).toHaveLength(2)
})

const bound = (id: keyof typeof CATALOG): BoundCommand => ({ id, title: CATALOG[id].title, group: CATALOG[id].group, def: CATALOG[id], run: () => undefined })

it('offers palette commands in catalog order, once each, matching word starts', () => {
  const all = [bound('side.toggle'), bound('issue.status'), bound('list.next'), bound('shortcuts.show'), bound('side.toggle'), bound('page.new')]
  expect(matchCommands(all, '').map((c) => c.id)).toEqual(['shortcuts.show', 'page.new', 'side.toggle', 'issue.status'])
  expect(matchCommands(all, 'pan').map((c) => c.id)).toEqual(['side.toggle'])
  expect(matchCommands(all, 'new pa').map((c) => c.id)).toEqual(['page.new'])
  expect(matchCommands(all, 'zzz')).toEqual([])
})

it('offers the screens of Settings once something is typed, after what the open screen can do', () => {
  const screen: BoundCommand = { id: 'settings:statuses', title: 'Settings: Statuses and types', group: 'Anywhere', def: { title: 'Settings: Statuses and types', group: 'Anywhere', palette: true, whenTyped: true }, run: () => {} }
  const status: BoundCommand = { id: 'issue.status', title: 'Change status', group: 'Issue', def: CATALOG['issue.status'], run: () => {} }
  expect(matchCommands([screen, status], 'status').map((c) => c.id)).toEqual(['issue.status', 'settings:statuses'])
  expect(matchCommands([screen, status], '').map((c) => c.id)).toEqual(['issue.status'])
})
