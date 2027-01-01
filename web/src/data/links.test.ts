import { QueryClient } from '@tanstack/react-query'
import { describe, expect, it } from 'vitest'
import { ApiError, type IssueLinksJSON, type IssueSummaryJSON, type IssueTitleJSON, type PageSummaryJSON, type TitlesJSON, type TypedLinkJSON } from './client'
import { KbData } from './kb'
import { filterIssues, filterPages, linksKeys, sortByLinked, treeHeadings, withExplicit, withoutExplicit } from './links'
import { MemoryOutbox } from './outbox'
import type { Transport } from './queue'
import { searchKey } from './search'

const ORG = '0198c9a0-0000-7000-8000-0000000000aa'
const ISSUE = '0198c9a0-0000-7000-8000-0000000000b1'

type Call = { name: string; payload: Record<string, unknown>; resolve: (v: unknown) => void; reject: (e: unknown) => void }
const tick = () => new Promise((r) => setTimeout(r, 0))

const page = (id: string, name: string, path = 'Nucleus'): PageSummaryJSON => ({ id, name, path, workspaceId: 'ws', folderId: 'f' })
const issue = (id: string, key: string, title: string, statusCategory: IssueTitleJSON['statusCategory'] = 'unstarted'): IssueTitleJSON => ({
  id,
  key,
  title,
  statusCategory,
  statusName: statusCategory === 'done' ? 'Done' : 'Todo',
  projectId: 'p',
})

function setup() {
  const qc = new QueryClient()
  const calls: Call[] = []
  const transport: Transport = (name, payload) => new Promise((resolve, reject) => calls.push({ name, payload, resolve, reject }))
  const kb = new KbData(qc, { transport, outbox: new MemoryOutbox(), retryDelays: [5], tabId: 'tab', locks: null })
  const events: unknown[] = []
  kb.links.onEvent((e) => events.push(e))
  return { qc, kb, links: kb.links, calls, events }
}

describe('link helpers', () => {
  it('sorts by link date, newest or oldest first', () => {
    const items = [
      { id: 'a', linkedAt: '2026-11-01T00:00:00Z' },
      { id: 'b', linkedAt: '2026-11-03T00:00:00Z' },
      { id: 'c', linkedAt: '2026-11-02T00:00:00Z' },
    ]
    expect(sortByLinked(items, 'newest').map((i) => i.id)).toEqual(['b', 'c', 'a'])
    expect(sortByLinked(items, 'oldest').map((i) => i.id)).toEqual(['a', 'c', 'b'])
  })

  it('filters pages: name prefix, then word start, then anywhere', () => {
    const pages = [page('1', 'Front squats'), page('2', 'Squats'), page('3', 'Mobility', 'Nucleus / Squat days'), page('4', 'Bench')]
    expect(filterPages(pages, 'squ').map((p) => p.name)).toEqual(['Squats', 'Front squats', 'Mobility'])
    expect(filterPages(pages, '').map((p) => p.name)).toEqual(['Bench', 'Front squats', 'Mobility', 'Squats'])
    expect(filterPages(pages, 'zzz')).toEqual([])
    const steps = [page('1', 'Step 10'), page('2', 'Step 9')]
    expect(filterPages(steps, 'step').map((p) => p.name)).toEqual(['Step 9', 'Step 10'])
  })

  it('lists open issues first and done issues last, matching key or title', () => {
    const issues = [issue('1', 'LIFE-1', 'Squats', 'done'), issue('2', 'LIFE-2', 'Run'), issue('3', 'BLD-7', 'Squat rack'), issue('4', 'LIFE-12', 'Swim')]
    expect(filterIssues(issues, '').map((i) => i.key)).toEqual(['LIFE-12', 'BLD-7', 'LIFE-2', 'LIFE-1'])
    expect(filterIssues(issues, 'squ').map((i) => i.key)).toEqual(['BLD-7', 'LIFE-1'])
    expect(filterIssues(issues, 'life-2').map((i) => i.key)[0]).toBe('LIFE-2')
  })

  it('reads the headings of a tree, nested ones included', () => {
    const doc = {
      content: [
        { type: 'heading', attrs: { id: 'h1', level: 1 }, content: [{ type: 'text', text: 'Setup' }] },
        { type: 'paragraph', attrs: { id: 'p' }, content: [{ type: 'text', text: 'x' }] },
        { type: 'callout', attrs: { id: 'c' }, content: [{ type: 'heading', attrs: { id: 'h2', level: 3 }, content: [] }] },
      ],
    }
    expect(treeHeadings(doc)).toEqual([
      { id: 'h1', level: 1, text: 'Setup' },
      { id: 'h2', level: 3, text: 'Untitled heading' },
    ])
  })

  it('adds and removes explicit links without touching content links', () => {
    const base: IssueLinksJSON = {
      issueId: ISSUE,
      outgoing: [{ ...page('p1', 'Spec'), linkedAt: '2026-11-01T00:00:00Z', content: true, explicit: false }],
      incoming: [],
      typed: [],
    }
    const both = withExplicit(base, page('p1', 'Spec'), 'l1', '2026-11-02T00:00:00Z')
    expect(both.outgoing).toEqual([{ ...base.outgoing[0], explicit: true, linkId: 'l1' }])
    const added = withExplicit(base, page('p2', 'Plan'), 'l2', '2026-11-02T00:00:00Z')
    expect(added.outgoing.map((p) => [p.id, p.content, p.explicit])).toEqual([
      ['p2', false, true],
      ['p1', true, false],
    ])
    expect(withoutExplicit(both, 'p1').outgoing).toEqual([{ ...base.outgoing[0], explicit: false, linkId: undefined }])
    expect(withoutExplicit(added, 'p2').outgoing.map((p) => p.id)).toEqual(['p1'])
  })
})

describe('links data layer', () => {
  it('links a page at once, then refreshes the issue and page reads when acknowledged', async () => {
    const s = setup()
    await s.kb.start('u')
    const key = linksKeys.issueLinks(ORG, ISSUE)
    s.qc.setQueryData<IssueLinksJSON>(key, { issueId: ISSUE, outgoing: [], incoming: [], typed: [] })
    s.links.linkIssuePage(ORG, ISSUE, page('p1', 'Squats'))
    expect(s.qc.getQueryData<IssueLinksJSON>(key)?.outgoing.map((p) => [p.name, p.explicit])).toEqual([['Squats', true]])
    await tick()
    expect(s.calls.map((c) => c.name)).toEqual(['links.LinkIssuePage'])
    expect(s.calls[0].payload).toMatchObject({ orgId: ORG, issueId: ISSUE, pageId: 'p1' })
    s.calls[0].resolve({ id: s.calls[0].payload.linkId })
    await tick()
    expect(s.qc.getQueryState(key)?.isInvalidated).toBe(true)
  })

  it('rolls a refused link back and says why', async () => {
    const s = setup()
    await s.kb.start('u')
    const key = linksKeys.issueLinks(ORG, ISSUE)
    s.qc.setQueryData<IssueLinksJSON>(key, { issueId: ISSUE, outgoing: [], incoming: [], typed: [] })
    s.links.linkIssuePage(ORG, ISSUE, page('p1', 'Squats'))
    await tick()
    s.calls[0].reject(new ApiError(404, 'not_found', 'page not found'))
    await tick()
    expect(s.qc.getQueryData<IssueLinksJSON>(key)?.outgoing).toEqual([])
    expect(s.events).toEqual([
      { kind: 'rejected', orgId: ORG, issueId: ISSUE, pageId: 'p1', name: 'Squats', message: 'Not found or no access.', unlink: false },
    ])
  })

  it('removes an explicit link at once and puts it back when refused', async () => {
    const s = setup()
    await s.kb.start('u')
    const key = linksKeys.issueLinks(ORG, ISSUE)
    const linked = { ...page('p1', 'Squats'), linkedAt: '2026-11-01T00:00:00Z', content: false, explicit: true, linkId: 'l1' }
    s.qc.setQueryData<IssueLinksJSON>(key, { issueId: ISSUE, outgoing: [linked], incoming: [], typed: [] })
    s.links.unlinkIssuePage(ORG, ISSUE, 'p1')
    expect(s.qc.getQueryData<IssueLinksJSON>(key)?.outgoing).toEqual([])
    await tick()
    s.calls[0].reject(new ApiError(403, 'forbidden', 'no'))
    await tick()
    expect(s.qc.getQueryData<IssueLinksJSON>(key)?.outgoing).toEqual([linked])
    expect(s.events).toHaveLength(1)
  })

  it('refreshes only the link reads a content save says changed, and the title index after renames', async () => {
    const s = setup()
    await s.kb.start('u')
    const bl = linksKeys.backlinks(ORG, 'p9')
    const other = linksKeys.backlinks(ORG, 'p8')
    const titles = linksKeys.titles(ORG)
    const found = searchKey(ORG, 'name', {})
    s.qc.setQueryData(found, [])
    s.qc.setQueryData(bl, { pageId: 'p9', issues: [], pages: [], linksOut: [] })
    s.qc.setQueryData(other, { pageId: 'p8', issues: [], pages: [], linksOut: [] })
    s.qc.setQueryData<TitlesJSON>(titles, { pages: [], issues: [], projects: [] })
    // A save that changed no link refreshes nothing.
    s.kb.updateContent(ORG, 'pg', { schemaVersion: 1, content: [] })
    await tick()
    s.calls[0].resolve({ id: 'pg', contentRevision: 2, revision: 2 })
    await tick()
    expect(s.qc.getQueryState(bl)?.isInvalidated).toBe(false)
    // One that did refreshes exactly the items it names.
    s.kb.updateContent(ORG, 'pg', { schemaVersion: 1, content: [{ type: 'paragraph', attrs: { id: 'x' } }] })
    await tick()
    s.calls[1].resolve({ id: 'pg', contentRevision: 3, revision: 3, linksChanged: [{ kind: 'page', id: 'pg' }, { kind: 'page', id: 'p9' }] })
    await tick()
    expect(s.qc.getQueryState(bl)?.isInvalidated).toBe(true)
    expect(s.qc.getQueryState(other)?.isInvalidated).toBe(false)
    expect(s.qc.getQueryState(titles)?.isInvalidated).toBe(false)
    expect(s.qc.getQueryState(found)?.isInvalidated).toBe(false)
    s.kb.renamePage(ORG, 'pg', 'New name')
    await tick()
    s.calls[2].resolve({ id: 'pg', name: 'New name', revision: 4 })
    await tick()
    expect(s.qc.getQueryState(titles)?.isInvalidated).toBe(true)
    expect(s.qc.getQueryState(found)?.isInvalidated).toBe(true)
  })

  it('refreshes issue links named by an acknowledged description write, and every link read after a status change', async () => {
    const s = setup()
    await s.kb.start('u')
    const mine = linksKeys.issueLinks(ORG, ISSUE)
    const page9 = linksKeys.backlinks(ORG, 'p9')
    s.qc.setQueryData<IssueLinksJSON>(mine, { issueId: ISSUE, outgoing: [], incoming: [], typed: [] })
    s.qc.setQueryData(page9, { pageId: 'p9', issues: [], pages: [], linksOut: [] })
    s.kb.issues.updateDescription(ORG, ISSUE, { schemaVersion: 1, content: [] })
    await tick()
    expect(s.calls[0].name).toBe('issues.UpdateDescription')
    s.calls[0].resolve({ id: ISSUE, contentRevision: 2, revision: 2 })
    await tick()
    expect(s.qc.getQueryState(mine)?.isInvalidated).toBe(false)
    s.kb.issues.updateDescription(ORG, ISSUE, { schemaVersion: 1, content: [{ type: 'paragraph', attrs: { id: 'y' } }] })
    await tick()
    s.calls[1].resolve({ id: ISSUE, contentRevision: 3, revision: 3, linksChanged: [{ kind: 'issue', id: ISSUE }] })
    await tick()
    expect(s.qc.getQueryState(mine)?.isInvalidated).toBe(true)
    expect(s.qc.getQueryState(page9)?.isInvalidated).toBe(false)

    s.kb.issues.setStatus(ORG, ISSUE, 'st-done')
    await tick()
    s.calls[2].resolve({ id: ISSUE, statusId: 'st-done', revision: 4 })
    await tick()
    expect(s.qc.getQueryState(page9)?.isInvalidated).toBe(true)
  })
})

describe('typed links between issues (FR-43)', () => {
  const OTHER = '0198c9a0-0000-7000-8000-0000000000b2'
  const brief = (id: string, key: string): IssueSummaryJSON => ({ id, key, title: key, projectId: 'p', projectName: 'P', status: { id: 's', name: 'Todo', category: 'unstarted' } })
  const empty = (id: string): IssueLinksJSON => ({ issueId: id, outgoing: [], incoming: [], typed: [] })

  it('shows a link at once on both issues, with the inverse words on the other, and refreshes both when acknowledged', async () => {
    const s = setup()
    await s.kb.start('u')
    const here = linksKeys.issueLinks(ORG, ISSUE)
    const there = linksKeys.issueLinks(ORG, OTHER)
    s.qc.setQueryData(here, empty(ISSUE))
    s.qc.setQueryData(there, empty(OTHER))
    s.links.linkIssues(ORG, brief(ISSUE, 'A-1'), brief(OTHER, 'A-2'), 'blocks')
    expect(s.qc.getQueryData<IssueLinksJSON>(here)?.typed?.map((l) => [l.type, l.issue.key])).toEqual([['blocks', 'A-2']])
    expect(s.qc.getQueryData<IssueLinksJSON>(there)?.typed?.map((l) => [l.type, l.issue.key])).toEqual([['is blocked by', 'A-1']])
    await tick()
    expect(s.calls[0].name).toBe('links.LinkIssues')
    expect(s.calls[0].payload).toMatchObject({ orgId: ORG, fromIssueId: ISSUE, toIssueId: OTHER, type: 'blocks' })
    s.calls[0].resolve({ id: s.calls[0].payload.linkId })
    await tick()
    expect(s.qc.getQueryState(here)?.isInvalidated).toBe(true)
    expect(s.qc.getQueryState(there)?.isInvalidated).toBe(true)
  })

  it('rolls a refused link back on both issues and says why', async () => {
    const s = setup()
    await s.kb.start('u')
    s.qc.setQueryData(linksKeys.issueLinks(ORG, ISSUE), empty(ISSUE))
    s.qc.setQueryData(linksKeys.issueLinks(ORG, OTHER), empty(OTHER))
    s.links.linkIssues(ORG, brief(ISSUE, 'A-1'), brief(OTHER, 'A-2'), 'relates')
    await tick()
    s.calls[0].reject(new ApiError(409, 'conflict', 'taken', { reason: 'link_taken' }))
    await tick()
    expect(s.qc.getQueryData<IssueLinksJSON>(linksKeys.issueLinks(ORG, ISSUE))?.typed).toEqual([])
    expect(s.qc.getQueryData<IssueLinksJSON>(linksKeys.issueLinks(ORG, OTHER))?.typed).toEqual([])
    expect(s.events).toEqual([
      { kind: 'rejected', orgId: ORG, issueId: ISSUE, pageId: OTHER, name: 'A-2', issueName: 'A-1', message: 'Those issues are already linked that way.', unlink: false, typed: true },
    ])
  })

  it('removes a link at once and puts it back when refused', async () => {
    const s = setup()
    await s.kb.start('u')
    const here = linksKeys.issueLinks(ORG, ISSUE)
    const link: TypedLinkJSON = { linkId: 'l1', type: 'duplicates', linkType: 'duplicates', outgoing: true, issue: brief(OTHER, 'A-2'), linkedAt: '2026-11-01T00:00:00Z' }
    s.qc.setQueryData<IssueLinksJSON>(here, { ...empty(ISSUE), typed: [link] })
    s.links.unlinkIssues(ORG, ISSUE, link)
    expect(s.qc.getQueryData<IssueLinksJSON>(here)?.typed).toEqual([])
    await tick()
    expect(s.calls[0].payload).toMatchObject({ orgId: ORG, issueId: ISSUE, linkId: 'l1' })
    s.calls[0].reject(new ApiError(403, 'forbidden', 'no'))
    await tick()
    expect(s.qc.getQueryData<IssueLinksJSON>(here)?.typed).toEqual([link])
    expect(s.events).toHaveLength(1)
  })
})
