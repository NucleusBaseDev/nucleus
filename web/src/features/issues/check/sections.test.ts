import { describe, expect, it } from 'vitest'
import type { DocNode } from '../../../editor/schema/model'
import { arrange, countCriteria, folds, missingWords } from './sections'

const words = (text: string): DocNode[] => (text ? [{ type: 'text', text }] : [])
const h = (text: string, level = 2): DocNode => ({ type: 'heading', attrs: { id: `${text}-${level}`, level }, content: words(text) })
const p = (text: string): DocNode => ({ type: 'paragraph', content: words(text) })
const tasks = (items: [string, boolean][], choice?: string): DocNode => ({
  type: 'taskList', ...(choice ? { attrs: { choice } } : {}), content: items.map(([text, checked]) => ({ type: 'taskItem', attrs: { checked }, content: [p(text)] })),
})
const text = (n: DocNode): string => n.text ?? (n.content ?? []).map(text).join('')
const told = (nodes: DocNode[] | undefined) => nodes?.map(text)

/** A heading's name goes into its section's title: every other block is in exactly one part, and in its order. */
function expectAllKept(blocks: DocNode[]) {
  const { outcome, criteria, rest } = arrange(blocks)
  const parts = [outcome?.blocks ?? [], criteria?.blocks ?? [], rest]
  const headings = blocks.filter((b) => (outcome && b.type === 'heading' && text(b).trim() === outcome.title) || (criteria && b.type === 'heading' && text(b).trim() === criteria.title))
  const placed = new Set(parts.flat())
  expect(parts.flat()).toHaveLength(placed.size)
  for (const b of blocks) expect(placed.has(b) || headings.includes(b), text(b)).toBe(true)
  for (const part of parts) expect(part).toEqual(blocks.filter((b) => part.includes(b)))
  expect(placed.size).toBe(blocks.length - (outcome ? 1 : 0) - (criteria ? 1 : 0))
}

describe('the check screen sorts a description', () => {
  it('puts Outcome and Acceptance criteria first, whatever their case and level, and the rest as written', () => {
    const blocks = [p('Intro'), h('Problem'), p('Too small'), h('ACCEPTANCE criteria', 3), tasks([['Big', true]]), h('Agent notes'), p('Look here'), h(' outcome ', 1), p('It is big')]
    const { outcome, criteria, rest } = arrange(blocks)
    expect(outcome?.title).toBe('outcome')
    expect(outcome?.heading).toEqual({ id: ' outcome -1', level: 1, text: 'outcome' })
    expect(told(outcome?.blocks)).toEqual(['It is big'])
    expect(told(criteria?.blocks)).toEqual(['Big'])
    expect(told(rest)).toEqual(['Intro', 'Problem', 'Too small', 'Agent notes', 'Look here'])
    expectAllKept(blocks)
  })

  it('keeps a second section with the same name in the rest, and takes the first that says something', () => {
    const blocks = [h('Outcome'), p(''), h('Outcome'), p('Done'), h('Outcome'), p('Done again')]
    expect(told(arrange(blocks).outcome?.blocks)).toEqual(['Done'])
    expect(told(arrange(blocks).rest)).toEqual(['Outcome', '', 'Outcome', 'Done again'])
    expectAllKept(blocks)
  })

  it('gives each its own blocks when one is written below the other', () => {
    const inside = [h('Outcome'), p('Done'), h('Acceptance criteria', 3), tasks([['Big', true]]), h('Left over', 3), p('Nothing'), h('Problem'), p('Small')]
    expect(told(arrange(inside).outcome?.blocks)).toEqual(['Done', 'Left over', 'Nothing'])
    expect(told(arrange(inside).criteria?.blocks)).toEqual(['Big'])
    expect(told(arrange(inside).rest)).toEqual(['Problem', 'Small'])
    expectAllKept(inside)
    const around = [h('Acceptance criteria'), tasks([['Big', false]]), h('Outcome', 3), p('Done')]
    expect(told(arrange(around).criteria?.blocks)).toEqual(['Big'])
    expect(told(arrange(around).outcome?.blocks)).toEqual(['Done'])
    expectAllKept(around)
    // An Outcome that only holds the criteria says nothing itself.
    const only = [h('Outcome'), h('Acceptance criteria', 3), tasks([['Big', true]])]
    expect(arrange(only).outcome).toBeUndefined()
    expect(told(arrange(only).criteria?.blocks)).toEqual(['Big'])
  })

  it('looks only at top-level headings that are nothing but the name', () => {
    const quoted: DocNode = { type: 'callout', content: [h('Outcome'), p('From another issue')] }
    const linked: DocNode = { type: 'heading', attrs: { level: 2 }, content: [{ type: 'text', text: 'Outcome' }, { type: 'issueRef', attrs: { issueId: 'x' } }] }
    const blocks = [quoted, linked, p('Of that one')]
    expect(arrange(blocks)).toEqual({ outcome: undefined, criteria: undefined, rest: blocks })
  })

  it('says what is missing', () => {
    const said = (blocks: DocNode[]) => missingWords(arrange(blocks))
    const criteria = [h('Acceptance criteria'), tasks([['Big', true]])]
    expect(said([h('Outcome'), p('Done'), ...criteria])).toBeUndefined()
    expect(said(criteria)).toBe('This issue has no Outcome.')
    expect(said([h('Outcome'), p('  '), ...criteria])).toBe('This issue has no Outcome. The full description is below.')
    expect(said([h('Outcome'), p('Done'), p('More'), h('Problem'), p('Small')])).toBe('This issue has no acceptance criteria. The full description is below.')
    expect(said([p('Just this')])).toBe('This issue has no Outcome and no acceptance criteria. The full description is below.')
    expect(said([])).toBe('This issue has no Outcome and no acceptance criteria.')
  })

  it('folds the rest by section, and a heading below another stays inside', () => {
    const chip: DocNode = { type: 'heading', attrs: { id: 'c', level: 2 }, content: [{ type: 'text', text: 'After ' }, { type: 'issueRef', attrs: { issueId: 'x' } }] }
    const rest = [p('Intro'), h('Problem'), p('Small'), h('Why', 3), p('Old'), h('', 2), chip, p('Later')]
    const all = folds(rest)
    expect(all.map((f) => f.title)).toEqual(['', 'Problem', 'After'])
    expect(all.map((f) => f.heading?.id)).toEqual([undefined, 'Problem-2', 'c'])
    expect(told(all[1].blocks)).toEqual(['Small', 'Why', 'Old', ''])
    expect(all[2].blocks).toEqual([chip, rest[7]])
    expect(folds([])).toEqual([])
  })

  it('counts the criteria, also nested ones, but not a list to choose from', () => {
    const nested = tasks([['One', true]])
    nested.content![0].content!.push(tasks([['Two', false]]))
    expect(countCriteria([nested, tasks([['A', true], ['B', false]], 'one')])).toEqual({ done: 1, total: 2 })
    expect(countCriteria([])).toEqual({ done: 0, total: 0 })
  })
})
