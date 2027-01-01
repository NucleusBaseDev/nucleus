// "I'm done choosing" on a page or an issue's description: the mark as this
// tab knows it, and the command that sets it. KbData has one of these for
// pages and IssuesData one for issues.

import type { QueryClient } from '@tanstack/react-query'
import { choicesIn } from '../editor/schema/choices'
import type { Doc } from '../editor/schema/model'
import { announce } from '../ui/announce'
import type { ApiError, ChoicesDoneJSON, SessionUser } from './client'
import type { OutboxEntry } from './outbox'
import type { CommandHandler, CommandQueue } from './queue'

/** What is known of the mark; `of` are the choices (choicesIn) that the server compared it with. */
export type MarkedChoices = {
  mark: ChoicesDoneJSON | null
  of: string | null
  /** Why the last try to mark them failed. */
  problem?: string
}

type Kind = 'page' | 'issue'
const COMMANDS = {
  page: { mark: 'kb.SetChoicesDone', write: 'kb.UpdatePageContent', id: 'pageId', area: 'kb' },
  issue: { mark: 'issues.SetChoicesDone', write: 'issues.UpdateDescription', id: 'issueId', area: 'issues' },
} as const

export const markedKey = (kind: Kind, orgId: string, id: string) => [COMMANDS[kind].area, orgId, 'choices', id] as const

type MarkP = { itemId: string; mark: ChoicesDoneJSON; of: string }

type Deps<Row> = {
  qc: QueryClient
  queue: CommandQueue
  /** The content_revision that the item's editor builds on, by item. */
  acked: ReadonlyMap<string, number>
  /** Reads the item's mark and content again; undefined when it can't. */
  read: (orgId: string, id: string) => Promise<{ mark: ChoicesDoneJSON | null; content: Doc } | undefined>
  /** Keeps the row that came with the answer. */
  keepRow: (orgId: string, row: Row) => void
  errorCopy: (err: ApiError) => string
}

export class ChoiceMarks<Row extends { choicesDone: ChoicesDoneJSON | null }> {
  private readonly kind: Kind
  private readonly deps: Deps<Row>
  /** The newest read of each item: an older answer changes nothing. */
  private readonly reads = new Map<string, number>()

  constructor(kind: Kind, deps: Deps<Row>) {
    this.kind = kind
    this.deps = deps
  }

  register() {
    this.deps.queue.register(COMMANDS[this.kind].mark, this.handler())
  }

  private held(orgId: string, id: string) {
    return this.deps.qc.getQueryData<MarkedChoices>(markedKey(this.kind, orgId, id))
  }
  private hold(orgId: string, id: string, next: MarkedChoices) {
    this.deps.qc.setQueryData<MarkedChoices>(markedKey(this.kind, orgId, id), next)
  }

  /** A read of the item brought its mark. One that still waits here wins over it. */
  received(orgId: string, id: string, mark: ChoicesDoneJSON | null, content: Doc) {
    this.reads.set(id, (this.reads.get(id) ?? 0) + 1)
    this.hold(orgId, id, { mark, of: choicesIn(content.content), problem: this.held(orgId, id)?.problem })
    this.deps.queue.reapply((e) => e.name === COMMANDS[this.kind].mark && e.target === id)
  }

  /** The item was saved: the mark is read again when its choices are others now, since the answer doesn't tell whether it still fits. */
  saved(orgId: string, id: string, content: Doc) {
    const held = this.held(orgId, id)
    if (held?.mark && !this.waiting(id) && choicesIn(content.content) !== held.of) void this.refresh(orgId, id)
  }

  private async refresh(orgId: string, id: string) {
    const read = (this.reads.get(id) ?? 0) + 1
    this.reads.set(id, read)
    // Offline or refused: what is on the screen still tells that a choice changed.
    const found = await this.deps.read(orgId, id).catch(() => undefined)
    if (found && this.reads.get(id) === read) this.received(orgId, id, found.mark, found.content)
  }

  /** The mark of the item that hasn't reached the server. */
  waiting(id: string): OutboxEntry | undefined {
    return this.lastOf(id, COMMANDS[this.kind].mark)
  }
  private lastOf(id: string, name: string) {
    return this.deps.queue.entries().findLast((e) => e.name === name && e.target === id)
  }

  /**
   * Marks the choices on the screen (`of`) as final, by this user. Save the
   * editor first: the mark goes after that save, and not at all when it is refused.
   */
  markDone(orgId: string, id: string, of: string, user: Pick<SessionUser, 'id' | 'username'>) {
    const { queue, acked } = this.deps
    const write = this.lastOf(id, COMMANDS[this.kind].write)
    const mark: ChoicesDoneJSON = { by: user.username, userId: user.id, user: user.username, kind: 'user', client: '', agent: '', at: new Date().toISOString(), current: true }
    queue.enqueue({
      orgId,
      name: COMMANDS[this.kind].mark,
      target: id,
      baseHint: acked.get(id) ?? write?.baseHint ?? 0,
      payload: { itemId: id, mark, of } satisfies MarkP,
      ...(write ? { meta: { follows: write.commandId } } : {}),
    })
  }

  /** The save that the next mark must follow was acknowledged at revision `rev`. */
  contentAcked(id: string, rev: number) {
    for (const e of this.deps.queue.entries()) if (e.name === COMMANDS[this.kind].mark && e.target === id && !e.sent) this.deps.queue.update(e, { baseHint: rev })
  }

  /** What keeps a later save apart from one that a waiting mark follows: merged into that, its choices would be marked too. */
  writeKey(id: string) {
    const mark = this.waiting(id)
    return mark ? `:${mark.commandId}` : ''
  }

  /** Puts the earlier mark back and says why, also to a screen reader that heard the new one. */
  private putBack(e: OutboxEntry, problem: string) {
    const { queue } = this.deps
    const prev = (e.prev as MarkedChoices | undefined) ?? { mark: null, of: null }
    for (const x of queue.entries()) if (x.name === e.name && x.target === e.target) queue.update(x, { prev })
    this.hold(e.orgId, e.target, { ...prev, problem })
    queue.reapply((x) => x.name === e.name && x.target === e.target)
    announce(problem)
  }

  private handler(): CommandHandler {
    return {
      // The server refuses to mark choices that aren't the ones on this screen.
      prepare: (e) => ({ orgId: e.orgId, [COMMANDS[this.kind].id]: e.target, done: true, seenRevision: e.baseHint ?? 0 }),
      apply: (e) => {
        const { mark, of } = e.payload as MarkP
        const prev: MarkedChoices = this.held(e.orgId, e.target) ?? { mark: null, of: null }
        this.hold(e.orgId, e.target, { mark, of })
        return prev
      },
      acked: (e, res) => {
        const row = res as Row
        this.reads.set(e.target, (this.reads.get(e.target) ?? 0) + 1)
        this.hold(e.orgId, e.target, { mark: row.choicesDone, of: (e.payload as MarkP).of })
        this.deps.keepRow(e.orgId, row)
      },
      rejected: (e, err) => {
        const changed = err.details?.reason === 'choices_changed' || err.details?.reason === 'no_choice_list'
        const problem = changed ? 'Someone else changed this before your choices were marked. Look at them and mark them again.' : `Your choices weren’t marked. ${this.deps.errorCopy(err)}`
        this.putBack(e, problem)
        if (changed) void this.refresh(e.orgId, e.target)
      },
      // The save before it was refused, or the reader gave up.
      discarded: (e) => this.putBack(e, 'Your choices weren’t saved, so they aren’t marked.'),
    }
  }
}
