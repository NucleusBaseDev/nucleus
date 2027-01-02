import { expect, it } from 'vitest'
import { toggled, validateActivitySearch } from './filters'

it('reads the filters from an address and drops the rest', () => {
  expect(validateActivitySearch({ actorKind: 'agent', action: 'create', itemKind: 'issue', range: '7d', actorId: 'u', client: 'Codex' }))
    .toEqual({ actorKind: 'agent', action: 'create', itemKind: 'issue', range: '7d', actorId: 'u', client: 'Codex' })
  expect(validateActivitySearch({ action: 'explode', actorKind: 'robot', itemKind: 3, range: '', client: '', since: '2026-12-31', projectId: ['p'] })).toEqual({})
})

it('takes a value, another one in its place, and off again', () => {
  const issues = toggled({ range: '7d' }, 'itemKind', 'issue')
  expect(issues).toEqual({ range: '7d', itemKind: 'issue' })
  expect(toggled(issues, 'itemKind', 'page')).toEqual({ range: '7d', itemKind: 'page' })
  expect(toggled(issues, 'itemKind', 'issue')).toEqual({ range: '7d' })
})
