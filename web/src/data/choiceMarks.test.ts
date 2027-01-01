import { QueryClient } from '@tanstack/react-query'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { choicesIn } from '../editor/schema/choices'
import type { Doc } from '../editor/schema/model'
import { subscribeAnnouncer } from '../ui/announce'
import { markedKey, type MarkedChoices } from './choiceMarks'
import * as client from './client'
import { ApiError, type ChoicesDoneJSON, type PageJSON } from './client'
import { KbData, kbKeys, type PageContent } from './kb'
import { MemoryOutbox } from './outbox'
import type { Transport } from './queue'

const ORG = 'org'
const ME = { id: 'me', username: 'ana' }
type Call = { name: string; payload: Record<string, unknown>; resolve: (v: unknown) => void; reject: (e: unknown) => void }

const colors = (chosen: string, title = 'Base'): Doc => ({
  schemaVersion: 1,
  content: [
    { type: 'heading', attrs: { level: 2 }, content: [{ type: 'text', text: title }] },
    { type: 'taskList', attrs: { choice: 'one' }, content: ['Red', 'Blue'].map((text) => ({ type: 'taskItem', attrs: { checked: text === chosen }, content: [{ type: 'paragraph', content: [{ type: 'text', text }] }] })) },
  ],
})
const of = (doc: Doc) => choicesIn(doc.content)!
const row = (revision: number, contentRevision: number) => ({ id: 'p', workspaceId: 'ws', folderId: 'home', name: 'Base', tag: '' as const, isTemplate: false, revision, contentRevision, createdBy: 'me', createdAt: '', updatedAt: '' })
const markBy = (by: string, current = true): ChoicesDoneJSON => ({ by, userId: 'u', user: by, kind: 'user', client: '', agent: '', at: '2026-12-01T10:24:00Z', current })

let calls: Call[], kb: KbData, qc: QueryClient, said: string[], quiet: () => void
const read = vi.spyOn(client, 'getPage')
const tick = () => new Promise((r) => setTimeout(r, 0))
const marked = () => qc.getQueryData<MarkedChoices>(markedKey('page', ORG, 'p'))
const serve = (content: Doc, contentRevision: number, choicesDone: ChoicesDoneJSON | null) =>
  read.mockResolvedValue({ ...row(contentRevision, contentRevision), content, choicesDone } satisfies PageJSON)

beforeEach(async () => {
  calls = []
  said = []
  quiet = subscribeAnnouncer((text) => said.push(text))
  qc = new QueryClient()
  const transport: Transport = (name, payload) => new Promise((resolve, reject) => calls.push({ name, payload, resolve, reject }))
  kb = new KbData(qc, { transport, outbox: new MemoryOutbox(), retryDelays: [5], tabId: 'tab', locks: null })
  await kb.start('me')
  serve(colors('Red'), 4, null)
  await qc.fetchQuery(kb.pageQuery(ORG, 'p'))
  read.mockClear()
})
afterEach(async () => {
  quiet()
  await kb.clear()
})

const write = (content: Doc) => kb.updateContent(ORG, 'p', content)
const done = (content: Doc) => kb.choices.markDone(ORG, 'p', of(content), ME)

it('marks the choices that are on the screen, at once, and keeps the server’s answer', async () => {
  expect(marked()).toMatchObject({ mark: null })
  done(colors('Red'))
  expect(marked()).toMatchObject({ mark: { by: 'ana', userId: 'me', current: true }, of: of(colors('Red')) })
  expect(calls).toMatchObject([{ name: 'kb.SetChoicesDone', payload: { orgId: ORG, pageId: 'p', done: true, seenRevision: 4 } }])
  calls[0].resolve({ ...row(5, 4), choicesDone: markBy('ana') })
  await tick()
  expect(marked()).toEqual({ mark: markBy('ana'), of: of(colors('Red')) })
  expect(kb.pageMeta(ORG, 'p')).toMatchObject({ revision: 5, contentRevision: 4 })
  expect(kb.pageMeta(ORG, 'p')).not.toHaveProperty('choicesDone')
})

it('marks after the save it follows, and keeps a later tick out of that save', async () => {
  write(colors('Blue', 'One'))
  // In flight: the next save waits, and the mark after it.
  write(colors('Blue'))
  done(colors('Blue'))
  write(colors('Red'))
  expect(calls).toHaveLength(1)
  calls[0].resolve(row(5, 5))
  await tick()
  expect(calls[1].payload).toMatchObject({ content: colors('Blue'), baseContentRevision: 5 })
  calls[1].resolve(row(6, 6))
  await tick()
  expect(calls[2]).toMatchObject({ name: 'kb.SetChoicesDone', payload: { seenRevision: 6 } })
  expect(marked()!.of).toBe(of(colors('Blue')))
  calls[2].resolve({ ...row(7, 6), choicesDone: markBy('ana') })
  await tick()
  expect(calls[3].payload).toMatchObject({ content: colors('Red'), baseContentRevision: 6 })
})

it('doesn’t mark choices whose save was refused, and says so', async () => {
  write(colors('Blue'))
  done(colors('Blue'))
  calls[0].reject(new ApiError(409, 'stale_revision', 'stale', { content: colors('Red', 'Newer'), contentRevision: 9 }))
  await vi.waitFor(() => expect(kb.staleOf('p')?.persisting).toBeUndefined())
  expect(marked()).toMatchObject({ mark: null, problem: 'Your choices weren’t saved, so they aren’t marked.' })
  expect(said).toEqual(['Your choices weren’t saved, so they aren’t marked.'])
  expect(calls.filter((c) => c.name === 'kb.SetChoicesDone')).toEqual([])
})

it('drops the mark too when the save it waits for goes because the one before it was refused', async () => {
  write(colors('Red', 'One'))
  // In flight: the next save waits, and the mark after it.
  write(colors('Blue'))
  done(colors('Blue'))
  calls[0].reject(new ApiError(409, 'stale_revision', 'stale', { content: colors('Red', 'Newer'), contentRevision: 9 }))
  await vi.waitFor(() => expect(marked()).toMatchObject({ mark: null, problem: 'Your choices weren’t saved, so they aren’t marked.' }))
  expect(kb.choices.waiting('p')).toBeUndefined()
  await kb.reloadFromServer(ORG, 'p')
  await tick()
  expect(calls.filter((c) => c.name === 'kb.SetChoicesDone')).toEqual([])
})

it('doesn’t mark choices that someone else changed meanwhile: it reads them again', async () => {
  done(colors('Red'))
  serve(colors('Blue'), 5, markBy('bo'))
  calls[0].reject(new ApiError(409, 'conflict', 'changed', { reason: 'choices_changed' }))
  await vi.waitFor(() => expect(marked()!.mark?.by).toBe('bo'))
  expect(marked()!.problem).toMatch(/^Someone else changed this/)
  expect(said).toEqual([marked()!.problem])
  expect(marked()!.of).toBe(of(colors('Blue')))
  // Only the mark was read: the tree the editor builds on stays.
  expect(qc.getQueryData<PageContent>(kbKeys.pageContent(ORG, 'p'))!.contentRevision).toBe(4)
})

it('puts the earlier mark back when the server refuses, with the reason', async () => {
  serve(colors('Red'), 4, markBy('bo', false))
  await kb.reloadFromServer(ORG, 'p')
  done(colors('Red'))
  calls[0].reject(new ApiError(403, 'forbidden', 'no'))
  await tick()
  expect(marked()).toMatchObject({ mark: { by: 'bo', current: false }, problem: 'Your choices weren’t marked. You don’t have access to change this.' })
})

it('asks whether a mark still fits after a save that changed a choice, and only then', async () => {
  serve(colors('Red'), 4, markBy('bo'))
  await kb.reloadFromServer(ORG, 'p')
  read.mockClear()
  write(colors('Red', 'Other title'))
  calls[0].resolve(row(5, 5))
  await tick()
  expect(read).not.toHaveBeenCalled()
  serve(colors('Blue'), 6, markBy('bo', false))
  write(colors('Blue'))
  calls[1].resolve(row(6, 6))
  await vi.waitFor(() => expect(marked()!.mark!.current).toBe(false))
  expect(read).toHaveBeenCalledOnce()
})

it('keeps a mark that waits over a read that came in meanwhile', async () => {
  done(colors('Red'))
  await kb.reloadFromServer(ORG, 'p')
  expect(marked()!.mark?.by).toBe('ana')
})
