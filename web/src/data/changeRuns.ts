// Which changes show as one line (FEN-327, FEN-306): those that one person or
// agent makes to one item in a row. An issue's history and Activity share the rule.

import { useState } from 'react'

/** Changes this close together are one run. */
const RUN_MS = 30 * 60_000

export type RunEntry = {
  id: string
  actorId: string
  actorKind: string
  client?: string
  command?: string
  /** An issue's history: a comment is an entry of its own kind, and every entry is about the issue. */
  kind?: string
  at?: string
  /** One entry may hold several saves, from the first to the last. */
  itemId?: string
  createdAt?: string
  updatedAt?: string
}

const COMMENTS = new Set(['issues.AddComment', 'issues.TrashComment', 'issues.RestoreComment'])

/** A comment always has its own line. */
const standsAlone = (e: RunEntry) => e.kind === 'comment' || COMMENTS.has(e.command ?? '')

const whoAndWhat = (e: RunEntry) => JSON.stringify([e.actorId, e.actorKind, e.client ?? '', e.itemId ?? ''])
const startOf = (e: RunEntry) => Date.parse(e.createdAt ?? e.at ?? '')
const endOf = (e: RunEntry) => Date.parse(e.updatedAt ?? e.at ?? '')

/** When the last of the changes was made. */
export const lastChange = (run: RunEntry[]) => new Date(Math.max(...run.map(endOf))).toISOString()

function together(a: RunEntry, b: RunEntry): boolean {
  if (standsAlone(a) || standsAlone(b) || whoAndWhat(a) !== whoAndWhat(b)) return false
  const [older, newer] = endOf(a) <= endOf(b) ? [a, b] : [b, a]
  return startOf(newer) - endOf(older) < RUN_MS
}

/** The entries in runs, in the order they came in: oldest or newest first. An entry that two pages hold counts once. */
export function runsOf<T extends RunEntry>(entries: T[]): T[][] {
  const runs: T[][] = []
  const seen = new Set<string>()
  for (const e of entries) {
    if (seen.has(e.id)) continue
    seen.add(e.id)
    const run = runs.at(-1)
    if (run && together(run.at(-1)!, e)) run.push(e)
    else runs.push([e])
  }
  return runs
}

/**
 * Gives each run a key that stays while changes join it at either end, live or
 * from an older page, so that its line stays open and keeps the focus.
 */
function keyed<T extends RunEntry>(runs: T[][], keys: Map<string, string>) {
  const used = new Set<string>()
  return runs.map((entries) => {
    const known = entries.map((e) => keys.get(e.id)).find((k) => k && !used.has(k))
    const key = known ?? entries.map((e) => e.id).find((id) => !used.has(id)) ?? entries[0].id
    used.add(key)
    for (const e of entries) keys.set(e.id, key)
    return { key, entries }
  })
}

/** The entries' runs, each with its key. */
export function useRuns<T extends RunEntry>(entries: T[]) {
  const [keys] = useState(() => new Map<string, string>())
  return keyed(runsOf(entries), keys)
}
