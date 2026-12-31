import { expect, it } from 'vitest'
import { IssueChanges } from './issueChanges'
import type { IssueRow } from './issueRows'

const row = (statusId: string, id = 'i') => ({ id, statusId }) as IssueRow

it('lists a change until a read that started after it settled', () => {
  const c = new IssueChanges()
  const before = c.mark()
  c.open('i', 'p', row('todo'))
  const during = c.mark()
  // A second change before the first settles belongs to it.
  c.saw(row('doing'))
  c.open('i', 'p', row('doing'))
  c.saw(row('done'))
  expect(c.since('p', c.mark())).toEqual([{ before: row('todo'), after: row('done') }])
  c.settle('i')
  const after = c.mark()
  expect(c.since('p', before)).toHaveLength(1)
  expect(c.since('p', during)).toHaveLength(1)
  expect(c.since('p', after)).toEqual([])
  expect(c.since('other', before)).toEqual([])
})

it('answers each read with the row as that read counted it', () => {
  const c = new IssueChanges()
  const first = c.mark()
  c.open('i', 'p', row('todo'))
  c.settle('i')
  const second = c.mark()
  c.open('i', 'p', row('doing'))
  c.settle('i', true)
  expect(c.since('p', first)).toEqual([{ before: row('todo'), after: undefined }])
  expect(c.since('p', second)).toEqual([{ before: row('doing'), after: undefined }])
})

it('forgets old settled changes, never one that waits', () => {
  const c = new IssueChanges()
  c.open('waiting', 'p', undefined)
  c.saw(row('todo', 'waiting'))
  for (let k = 0; k < 600; k++) {
    c.open(`i${k}`, 'p', undefined)
    c.saw(row('todo', `i${k}`))
    c.settle(`i${k}`)
  }
  const ids = c.since('p', 0).map((x) => x.after?.id)
  expect(ids).toHaveLength(500)
  expect(ids).toContain('waiting')
  expect(ids).toContain('i599')
  expect(ids).not.toContain('i0')
})
