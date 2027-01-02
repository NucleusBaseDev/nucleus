// @vitest-environment jsdom
import { renderHook } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { lastChange, runsOf, useRuns, type RunEntry } from './changeRuns'

const at = (minutes: number) => new Date(Date.UTC(2026, 11, 31, 9, minutes)).toISOString()
const entry = (id: string, minutes: number, over: Partial<RunEntry> = {}): RunEntry => ({ id, actorId: 'u', actorKind: 'agent', client: 'Claude Code', at: at(minutes), ...over })
const ids = (runs: RunEntry[][]) => runs.map((r) => r.map((e) => e.id).join(''))

describe('runs', () => {
  it('joins changes less than 30 minutes apart, oldest or newest first', () => {
    const entries = [entry('a', 0), entry('b', 29), entry('c', 58), entry('d', 88)]
    expect(ids(runsOf(entries))).toEqual(['abc', 'd'])
    expect(ids(runsOf(entries.toReversed()))).toEqual(['d', 'cba'])
  })

  it('starts a new one for a comment, someone else and another item', () => {
    expect(ids(runsOf([entry('a', 0), entry('b', 1, { kind: 'comment' }), entry('c', 2, { kind: 'comment' }), entry('d', 3)]))).toEqual(['a', 'b', 'c', 'd'])
    expect(ids(runsOf([entry('a', 0), entry('b', 1, { command: 'issues.AddComment' }), entry('c', 2)]))).toEqual(['a', 'b', 'c'])
    expect(ids(runsOf([entry('a', 0), entry('b', 1, { client: 'Codex' }), entry('c', 2, { actorKind: 'user', client: undefined })]))).toEqual(['a', 'b', 'c'])
    expect(ids(runsOf([entry('a', 0, { itemId: 'x' }), entry('b', 1, { itemId: 'y' }), entry('c', 2, { itemId: 'x' })]))).toEqual(['a', 'b', 'c'])
  })

  it('measures from the last save of an entry, and counts one that two pages hold once', () => {
    const saves = (id: string, first: number, last: number) => entry(id, 0, { at: undefined, createdAt: at(first), updatedAt: at(last) })
    expect(ids(runsOf([saves('b', 60, 61), saves('a', 0, 40), saves('a', 0, 40)]))).toEqual(['ba'])
    const history = [entry('a', 0, { updatedAt: at(45) }), entry('b', 20), entry('c', 46)]
    expect(ids(runsOf(history))).toEqual(['abc'])
    expect([lastChange(history), lastChange(history.slice(0, 2))]).toEqual([at(46), at(45)])
  })

  it('keeps the key of a run that grows at either end', () => {
    const [a, b, c, d] = [entry('a', 0), entry('b', 5), entry('c', 10), entry('d', 90)]
    const { result, rerender } = renderHook(({ entries }) => useRuns(entries), { initialProps: { entries: [b] } })
    const [{ key }] = result.current
    rerender({ entries: [a, b, c, d] })
    expect(result.current.map((r) => r.key)).toEqual([key, 'd'])
    // A comment that comes back splits it: two keys.
    rerender({ entries: [a, entry('x', 2, { kind: 'comment' }), b, c, d] })
    expect(new Set(result.current.map((r) => r.key)).size).toBe(4)
  })
})
