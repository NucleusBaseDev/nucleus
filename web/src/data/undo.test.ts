// @vitest-environment jsdom
import { QueryClient } from '@tanstack/react-query'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import * as client from './client'
import { ApiError, type FolderJSON, type IssueJSON, type PageMetaJSON } from './client'
import { issuesKeys, type IdList, type IssueRow, type ProjectRow } from './issues'
import { KbData, kbKeys, type TreeIds } from './kb'
import { MemoryOutbox } from './outbox'
import type { Transport } from './queue'
import type { Undo } from './undo'

const ORG = 'org'
const P = 'project-1'

type Call = { name: string; payload: Record<string, unknown>; resolve: (v: unknown) => void; reject: (e: unknown) => void }

const issueJSON = (id: string, n: number, more: Partial<IssueJSON> = {}): IssueJSON => ({
  id, projectId: P, number: n, key: `BLD-${n}`, title: id, statusId: 'todo', typeId: 'task', priority: 'none', assigneeId: '', labelIds: [], dueDate: '',
  parentId: '', claim: null, rank: String(500_000_000_000 - n), custom: {}, revision: 1, contentRevision: 1, createdBy: 'u', createdAt: '', updatedAt: '',
  statusChangedAt: null, doneAt: null, ...more,
})

/** What the server says about an issue when an undo reads it again. */
let server: Record<string, IssueJSON | ApiError>
const offline = () => { for (const k of Object.keys(server)) delete server[k] }

beforeEach(() => {
  server = {}
  vi.spyOn(client, 'getIssueByKey').mockImplementation(async (_org, key) => {
    const found = server[key]
    if (!found) throw new ApiError(0, 'unavailable', 'offline')
    if (found instanceof ApiError) throw found
    return { issue: { ...found, description: { schemaVersion: 1, content: [] } } } as unknown as Awaited<ReturnType<typeof client.getIssueByKey>>
  })
})
afterEach(() => vi.restoreAllMocks())

const tick = () => new Promise((r) => setTimeout(r, 0))

/** Issues a to d, top to bottom in the order by hand. */
async function setup() {
  const qc = new QueryClient()
  const calls: Call[] = []
  const transport: Transport = (name, payload) => new Promise((resolve, reject) => calls.push({ name, payload, resolve, reject }))
  const kb = new KbData(qc, { transport, outbox: new MemoryOutbox(), retryDelays: [5], tabId: 'tab', locks: null })
  await kb.start('u')
  qc.setQueryData(issuesKeys.project(ORG, P), { id: P, workspaceId: 'ws', name: 'Build', keyPrefix: 'BLD', revision: 1, openCount: 0, statuses: [] } as unknown as ProjectRow)
  const all = [issueJSON('a', 4), issueJSON('b', 3), issueJSON('c', 2), issueJSON('d', 1)]
  for (const i of all) {
    qc.setQueryData(issuesKeys.issueRow(ORG, i.id), i)
    server[i.key] = i
  }
  qc.setQueryData<IdList>(issuesKeys.issueList(ORG, P), { ids: all.map((i) => i.id), loaded: true })
  const row = (id: string) => qc.getQueryData<IssueRow>(issuesKeys.issueRow(ORG, id))!
  const order = () => ['a', 'b', 'c', 'd'].sort((x, y) => (row(x).rank! < row(y).rank! ? -1 : 1)).join('')
  /** The server accepts the change that waits. */
  const accept = async (more: Partial<IssueJSON> = {}) => {
    await tick()
    const call = calls.at(-1)!
    const was = row(call.payload.issueId as string)
    const now = { ...was, ...more, revision: was.revision + 1 } as IssueJSON
    server[now.key] = now
    call.resolve(now)
    await tick()
  }
  const refusals: unknown[] = []
  kb.undo.onRefused((e) => refusals.push(e))
  const ids = () => qc.getQueryData<IdList>(issuesKeys.issueList(ORG, P))!.ids
  return { qc, kb, issues: kb.issues, calls, row, order, accept, refusals, ids }
}
const refusal = (code: 'forbidden' | 'not_found' | 'validation', details?: Record<string, unknown>) => new ApiError(403, code, 'no', details)
const names = (calls: Call[]) => calls.map((c) => c.name)

it('takes back a status as a change of its own', async () => {
  const s = await setup()
  const undo = s.kb.undo.record(() => s.issues.setStatus(ORG, 'a', 'done'))!
  await s.accept()
  expect(await s.kb.undo.run(undo)).toMatchObject({ undone: ['BLD-4'], changed: [] })
  expect(s.row('a').statusId).toBe('todo')
  await tick()
  expect(s.calls[1]).toMatchObject({ name: 'issues.SetStatus', payload: { orgId: ORG, issueId: 'a', statusId: 'todo' } })
})

it('offers nothing for a change that changes nothing, or is no move', async () => {
  const s = await setup()
  expect(s.kb.undo.record(() => {})).toBeNull()
  expect(s.kb.undo.record(() => s.issues.setStatus(ORG, 'a', 'todo'))).toBeNull()
  expect(s.kb.undo.record(() => s.issues.setDueDate(ORG, 'a', '2027-01-01'))).toBeNull()
})

it.each<[string, (s: Awaited<ReturnType<typeof setup>>) => void, Partial<IssueRow>]>([
  ['type', (s) => s.issues.setType(ORG, 'a', 'bug'), { typeId: 'task' }],
  ['priority', (s) => s.issues.setPriority(ORG, 'a', 'high'), { priority: 'none' }],
  ['assignee', (s) => s.issues.setAssignee(ORG, 'a', 'ana'), { assigneeId: '' }],
  ['parent', (s) => s.issues.setParent(ORG, 'a', 'b'), { parentId: '' }],
  ['label', (s) => s.issues.changeLabels(ORG, 'a', ['ui'], []), { labelIds: [] }],
])('takes back a move to another %s', async (_name, change, was) => {
  const s = await setup()
  const undo = s.kb.undo.record(() => change(s))!
  expect(s.row('a')).not.toMatchObject(was)
  await s.accept()
  await s.kb.undo.run(undo)
  expect(s.row('a')).toMatchObject(was)
})

it('leaves labels that came since alone, and still takes back the move', async () => {
  const s = await setup()
  const undo = s.kb.undo.record(() => s.issues.changeLabels(ORG, 'a', ['ui'], []))!
  await s.accept()
  server['BLD-4'] = issueJSON('a', 4, { labelIds: ['ui', 'docs'], revision: 9 })
  expect((await s.kb.undo.run(undo)).undone).toEqual(['BLD-4'])
  expect(s.row('a').labelIds).toEqual(['docs'])
})

it.each([
  ['down', 'a', { after: 'c', before: 'd' }, 'bcad', { before: 'b' }],
  ['up', 'd', { before: 'a' }, 'dabc', { after: 'c' }],
  ['from the middle', 'b', { after: 'd' }, 'acdb', { after: 'a', before: 'c' }],
])('takes an issue moved %s back between its neighbours', async (_name, id, to, moved, back) => {
  const s = await setup()
  const undo = s.kb.undo.record(() => s.issues.reorder(ORG, id, to))!
  expect(s.order()).toBe(moved)
  // The server's own rank counts as what the move left.
  await s.accept({ rank: `${s.row(id).rank}V` })
  await s.kb.undo.run(undo)
  expect(s.order()).toBe('abcd')
  await tick()
  expect(s.calls[1]).toMatchObject({ name: 'issues.Reorder', payload: { issueId: id, ...back } })
})

it('takes back the column and the place together, in order, while both wait', async () => {
  const s = await setup()
  offline()
  const undo = s.kb.undo.record(() => {
    s.issues.setStatus(ORG, 'a', 'done')
    s.issues.reorder(ORG, 'a', { after: 'd' }, true)
  })!
  expect(await s.kb.undo.run(undo)).toMatchObject({ undone: ['BLD-4'], changed: [] })
  expect(s.row('a').statusId).toBe('todo')
  expect(s.order()).toBe('abcd')
  expect(client.getIssueByKey).not.toHaveBeenCalled()
  for (let i = 0; i < 4; i++) await s.accept()
  expect(names(s.calls)).toEqual(['issues.SetStatus', 'issues.Reorder', 'issues.SetStatus', 'issues.Reorder'])
  expect(s.calls.map((c) => c.payload.statusId)).toEqual(['done', undefined, 'todo', undefined])
})

it('changes nothing when someone changed the item, or it is gone', async () => {
  const s = await setup()
  const undo = s.kb.undo.record(() => s.issues.setStatus(ORG, 'a', 'review'))!
  await s.accept()
  server['BLD-4'] = issueJSON('a', 4, { statusId: 'done', revision: 9 })
  expect(await s.kb.undo.run(undo)).toMatchObject({ undone: [], changed: ['BLD-4'] })
  expect(s.row('a').statusId).toBe('done')
  const again = s.kb.undo.record(() => s.issues.setStatus(ORG, 'b', 'review'))!
  await s.accept()
  server['BLD-3'] = new ApiError(404, 'trashed', 'in the trash')
  expect(await s.kb.undo.run(again)).toMatchObject({ undone: [], changed: ['BLD-3'] })
  expect(s.calls).toHaveLength(2)
})

it('goes by what the tab knows when the server can’t be reached', async () => {
  const s = await setup()
  const undo = s.kb.undo.record(() => s.issues.setStatus(ORG, 'a', 'review'))!
  await s.accept()
  offline()
  expect((await s.kb.undo.run(undo)).undone).toEqual(['BLD-4'])
})

it('takes several items back, and names the one it left alone', async () => {
  const s = await setup()
  offline()
  const undo = s.kb.undo.record(() => {
    for (const id of ['a', 'b', 'c']) s.issues.setStatus(ORG, id, 'review')
  })!
  await tick()
  for (const [i, n] of [['a', 4], ['b', 3], ['c', 2]].entries()) s.calls[i].resolve(issueJSON(n[0] as string, n[1] as number, { statusId: 'review', revision: 2 }))
  await tick()
  s.qc.setQueryData(issuesKeys.issueRow(ORG, 'b'), issueJSON('b', 3, { statusId: 'done', revision: 3 }))
  expect(await s.kb.undo.run(undo)).toMatchObject({ undone: ['BLD-4', 'BLD-2'], changed: ['BLD-3'] })
  expect(['a', 'b', 'c'].map((id) => s.row(id).statusId)).toEqual(['todo', 'done', 'todo'])
})

it('has nothing to take back once the server refuses the change, and drops an undo that waits behind it', async () => {
  const s = await setup()
  const undo = s.kb.undo.record(() => {
    s.issues.setStatus(ORG, 'a', 'done')
    s.issues.reorder(ORG, 'a', { after: 'd' }, true)
  })!
  undo.onRefused = vi.fn()
  await s.kb.undo.run(undo)
  await tick()
  s.calls[0].reject(refusal('forbidden'))
  await tick()
  expect(undo.onRefused).toHaveBeenCalledOnce()
  expect(s.kb.queue.entries()).toHaveLength(0)
  expect(s.calls).toHaveLength(1)
  expect(s.row('a').statusId).toBe('todo')
  expect(s.order()).toBe('abcd')
  expect(s.refusals).toEqual([])
})

it('says why the server refused an undo, once, and shows what the server has', async () => {
  const s = await setup()
  const events: unknown[] = []
  s.issues.onEvent((e) => events.push(e))
  const undo = s.kb.undo.record(() => s.issues.setStatus(ORG, 'a', 'done'))!
  await s.accept()
  events.length = 0
  await s.kb.undo.run(undo)
  await tick()
  s.calls[1].reject(refusal('validation', { reason: 'status' }))
  await tick()
  expect(s.row('a').statusId).toBe('done')
  expect(s.refusals).toEqual([{ orgId: ORG, label: 'BLD-4', message: 'That status isn’t one of this project’s.', changed: false }])
  expect(events).toEqual([])
})

/** The server fails on the call at `n` and every try after it, until nothing is sent any more. */
async function keepFailing(s: Awaited<ReturnType<typeof setup>>, n: number) {
  const { commandId } = s.kb.queue.entries()[0]
  const state = () => s.kb.queue.find((e) => e.commandId === commandId)?.state ?? 'failed'
  for (let i = n; state() !== 'failed'; i++) {
    await vi.waitFor(() => expect(s.calls.length).toBeGreaterThan(i))
    s.calls[i].reject(new ApiError(500, 'unavailable', 'broken'))
    await tick()
  }
}

it('gives up a change the server kept failing on, and lets other changes of the issue go on', async () => {
  const s = await setup()
  offline()
  const undo = s.kb.undo.record(() => {
    s.issues.setStatus(ORG, 'a', 'done')
    s.issues.reorder(ORG, 'a', { after: 'd' }, true)
  })!
  await keepFailing(s, 0)
  s.issues.setPriority(ORG, 'a', 'high')
  const sent = s.calls.length
  expect(await s.kb.undo.run(undo)).toMatchObject({ undone: ['BLD-4'], changed: [] })
  expect(s.row('a')).toMatchObject({ statusId: 'todo', priority: 'high' })
  expect(s.order()).toBe('abcd')
  await tick()
  expect(names(s.calls.slice(sent))).toEqual(['issues.SetPriority'])
  expect(s.kb.queue.entries()).toHaveLength(1)
})

it('gives up a change that fails for good while its undo waits behind it', async () => {
  const s = await setup()
  offline()
  const undo = s.kb.undo.record(() => s.issues.setStatus(ORG, 'a', 'done'))!
  await s.kb.undo.run(undo)
  await keepFailing(s, 0)
  expect(s.kb.queue.entries()).toHaveLength(0)
  expect(s.row('a').statusId).toBe('todo')
})

it('still takes back the column when the server refuses the place', async () => {
  const s = await setup()
  offline()
  const undo = s.kb.undo.record(() => {
    s.issues.setStatus(ORG, 'a', 'done')
    s.issues.reorder(ORG, 'a', { after: 'd' }, true)
  })!
  await s.accept()
  await s.kb.undo.run(undo)
  s.calls[1].reject(refusal('validation'))
  await tick()
  expect(s.row('a').statusId).toBe('todo')
  expect(s.calls[2]).toMatchObject({ name: 'issues.SetStatus', payload: { statusId: 'todo' } })
})

it('knows a change made while it waited for the server', async () => {
  const s = await setup()
  const undo = s.kb.undo.record(() => s.issues.setStatus(ORG, 'a', 'review'))!
  await s.accept()
  const running = s.kb.undo.run(undo)
  s.kb.undo.record(() => s.issues.setStatus(ORG, 'a', 'done'))
  expect(await running).toEqual({ undone: [], changed: ['BLD-4'], newer: true })
  expect(s.row('a').statusId).toBe('done')
})

// ---- trash --------------------------------------------------------------------

/** a went to the trash with b, and let c go. */
async function trashed() {
  const s = await setup()
  s.qc.setQueryData(issuesKeys.issueRow(ORG, 'b'), { ...s.row('b'), parentId: 'a' })
  const ref = (id: string) => ({ kind: 'issue', id })
  const res = { trashUnitId: 'unit', items: [ref('a'), ref('b')], detached: [ref('c')] }
  s.qc.setQueryData<IdList>(issuesKeys.issueList(ORG, P), { ids: ['c', 'd'], loaded: true })
  const undo: Undo = s.kb.undo.ofTrash(ORG, s.row('a'), 'ws', res)
  return { ...s, undo }
}

it('restores a trashed issue with its sub-issues at once, and puts back those it let go', async () => {
  const s = await trashed()
  expect(await s.kb.undo.run(s.undo)).toMatchObject({ undone: ['BLD-4', 'BLD-2'], changed: [] })
  expect(s.ids()).toEqual(['a', 'b', 'c', 'd'])
  expect(s.row('c').parentId).toBe('a')
  await tick()
  // The sub-issue waits for its parent.
  expect(s.calls).toHaveLength(1)
  expect(s.calls[0]).toMatchObject({ name: 'history.RestoreWorkspaceItem', payload: { orgId: ORG, workspaceId: 'ws', itemKind: 'issue', itemId: 'a', trashUnitId: 'unit' } })
  s.calls[0].resolve({})
  await tick()
  expect(s.calls[1]).toMatchObject({ name: 'issues.SetParent', payload: { issueId: 'c', parentId: 'a' } })
})

it('leaves a sub-issue that got another parent since', async () => {
  const s = await trashed()
  server['BLD-2'] = issueJSON('c', 2, { parentId: 'd', revision: 5 })
  expect(await s.kb.undo.run(s.undo)).toMatchObject({ undone: ['BLD-4'], changed: ['BLD-2'] })
  expect(s.row('c').parentId).toBe('d')
})

it('takes the restore back when someone restored or deleted it meanwhile', async () => {
  const s = await trashed()
  await s.kb.undo.run(s.undo)
  await tick()
  s.calls[0].reject(refusal('not_found'))
  await tick()
  expect(s.ids()).toEqual(['c', 'd'])
  expect(s.row('c').parentId).toBe('')
  expect(s.kb.queue.entries()).toHaveLength(0)
  expect(s.refusals).toEqual([{ orgId: ORG, label: 'BLD-4', message: 'Not found or no access.', changed: true }])
})

it('gives a restore up when the server keeps failing, and says so', async () => {
  const s = await trashed()
  await s.kb.undo.run(s.undo)
  for (let i = 0; i < 20 && s.ids().length > 2; i++) {
    await vi.waitFor(() => expect(s.calls.length).toBeGreaterThan(i))
    s.calls[i].reject(new ApiError(500, 'unavailable', 'broken'))
    await tick()
  }
  expect(s.ids()).toEqual(['c', 'd'])
  expect(s.kb.queue.entries()).toHaveLength(0)
  expect(s.refusals).toEqual([{ orgId: ORG, label: 'BLD-4', message: 'Couldn’t save. Try again.', changed: false }])
})

// ---- pages and folders ----------------------------------------------------------

async function tree() {
  const s = await setup()
  const folder = (id: string, parentId: string | null) => ({ id, workspaceId: 'ws', parentId, name: id, revision: 1 }) as unknown as FolderJSON
  const page = (folderId: string, revision = 1) => ({ id: 'page', workspaceId: 'ws', folderId, name: 'Notes', revision }) as unknown as PageMetaJSON
  const state = { folders: [folder('home', null), folder('f1', 'home'), folder('f2', 'home')], pages: [page('f1')] }
  const read = vi.spyOn(client, 'getTree').mockImplementation(async () => ({ workspaceId: 'ws', homeFolderId: 'home', ...state }) as unknown as Awaited<ReturnType<typeof client.getTree>>)
  await s.qc.fetchQuery(s.kb.treeQuery(ORG, 'ws'))
  return { ...s, state, folder, page, read }
}

it('takes back the move of a page and of a folder', async () => {
  const s = await tree()
  const page = s.kb.undo.record(() => s.kb.movePage(ORG, 'page', 'f2'))!
  await tick()
  s.state.pages = [s.page('f2', 2)]
  s.calls[0].resolve(s.page('f2', 2))
  await tick()
  expect(await s.kb.undo.run(page)).toMatchObject({ undone: ['Notes'], changed: [] })
  expect(s.kb.pageMeta(ORG, 'page')?.folderId).toBe('f1')
  const folder = s.kb.undo.record(() => s.kb.moveFolder(ORG, 'f2', 'f1'))!
  await s.kb.undo.run(folder)
  expect(s.kb.folder(ORG, 'f2')?.parentId).toBe('home')
  await tick()
  expect(s.calls.slice(1).map((c) => c.payload)).toEqual([{ orgId: ORG, pageId: 'page', folderId: 'f1' }, { orgId: ORG, folderId: 'f2', parentId: 'f1' }])
})

it('leaves a page that someone moved or trashed', async () => {
  const s = await tree()
  const move = async () => {
    const undo = s.kb.undo.record(() => s.kb.movePage(ORG, 'page', 'f2'))!
    await tick()
    s.calls.at(-1)!.resolve(s.page('f2', 2))
    await tick()
    return undo
  }
  const undo = await move()
  s.state.pages = [s.page('home', 3)]
  expect(await s.kb.undo.run(undo)).toMatchObject({ undone: [], changed: ['Notes'] })
  const again = s.kb.undo.record(() => s.kb.movePage(ORG, 'page', 'f2'))!
  await tick()
  s.calls.at(-1)!.resolve(s.page('f2', 4))
  await tick()
  s.state.pages = []
  expect(await s.kb.undo.run(again)).toMatchObject({ undone: [], changed: ['Notes'] })
  expect(s.qc.getQueryData<TreeIds>(kbKeys.tree(ORG, 'ws'))?.pageIds).toEqual([])
})

it('drops a page’s waiting undo when its move is refused', async () => {
  const s = await tree()
  const undo = s.kb.undo.record(() => s.kb.movePage(ORG, 'page', 'f2'))!
  await s.kb.undo.run(undo)
  await tick()
  s.calls[0].reject(refusal('forbidden'))
  await tick()
  expect(s.kb.queue.entries()).toHaveLength(0)
  expect(s.kb.pageMeta(ORG, 'page')?.folderId).toBe('f1')
})
