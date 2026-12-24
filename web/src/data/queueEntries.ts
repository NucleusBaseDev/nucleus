// The commands themselves: how one is made, which one a new edit merges into,
// and which wait for which. Nothing here changes the queue.

import { v7 as uuidv7 } from 'uuid'
import type { ApiError } from './client'
import type { OutboxEntry } from './outbox'
import type { EnqueueInput } from './queueTypes'

type Owner = { seq: number; userId: string; tabId: string }

/** A new command, as it is stored. */
export function commandEntry(input: EnqueueInput, owner: Owner): OutboxEntry {
  return {
    commandId: uuidv7(),
    seq: owner.seq,
    userId: owner.userId,
    tabId: owner.tabId,
    orgId: input.orgId,
    name: input.name,
    target: input.target,
    deps: input.deps ?? [],
    lane: input.lane,
    coalesce: input.coalesce,
    payload: input.payload,
    baseHint: input.baseHint,
    create: input.create,
    meta: input.meta,
    state: 'queued',
  }
}

/** An edit to an older stored conflict: kept like a refused one, never sent. */
export function conflictEntry(input: EnqueueInput, owner: Owner, latest: unknown, latestRevision: number): OutboxEntry {
  return {
    commandId: uuidv7(), seq: owner.seq, userId: owner.userId, tabId: owner.tabId,
    orgId: input.orgId, name: input.name, target: input.target, deps: input.deps ?? [],
    payload: input.payload, baseHint: input.baseHint, state: 'conflict',
    error: { code: 'stale_revision', message: 'Conflict restored', details: { content: latest, contentRevision: latestRevision } },
  }
}

/** The part of a refusal that is stored with the command. */
export function errorOf(err: ApiError): OutboxEntry['error'] {
  return { code: err.code, message: err.message, details: err.details }
}

/** Queued and never sent: it can still be merged into or dropped. */
export function unsent(e: OutboxEntry) {
  return e.state === 'queued' && !e.sent
}

/** An edit refused as stale whose conflict could not be stored. */
export function unstoredConflict(e: OutboxEntry) {
  return e.state === 'failed' && e.error?.code === 'stale_revision'
}

/** Whether the command at `i` waits for an earlier one. */
export function blocked(list: readonly OutboxEntry[], i: number) {
  const e = list[i]
  // Items whose commands wait for the user (failed, conflict), or wait on
  // one that does: those don't hold their lane.
  const stuck = new Set<string>()
  for (let j = 0; j < i; j++) {
    const o = list[j]
    if (o.target === e.target || e.deps.includes(o.target)) return true
    if (!e.lane) continue
    if (o.state === 'failed' || o.state === 'conflict' || (o.state === 'queued' && [o.target, ...o.deps].some((id) => stuck.has(id)))) stuck.add(o.target)
    else if (o.lane === e.lane) return true
  }
  return false
}

/** `e` and every command that depends on what it creates (transitively), except those already on their way. */
export function withDependents(list: readonly OutboxEntry[], e: OutboxEntry) {
  const ids = new Set([e.target])
  const found = [e]
  for (const x of list) {
    if (x === e || x.state === 'inflight') continue
    if (ids.has(x.target) || x.deps.some((d) => ids.has(d))) {
      found.push(x)
      if (x.create) ids.add(x.target)
    }
  }
  return found
}
