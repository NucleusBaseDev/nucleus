import { describe, expect, it } from 'vitest'
import { actorName, sinceOf, verb } from './activity'

describe('activity words', () => {
  it('names the actor without the agent client', () => {
    expect(actorName({ actorLabel: 'Vipin (Claude Code)', actorKind: 'agent', client: 'Claude Code' })).toBe('Vipin')
    expect(actorName({ actorLabel: 'Vipin', actorKind: 'user' })).toBe('Vipin')
  })

  it('says what an entry did', () => {
    expect(verb({ action: 'create', command: 'kb.CreatePage', changedFields: ['name'] })).toBe('created')
    expect(verb({ action: 'trash', command: 'history.TrashItem', changedFields: [] })).toBe('moved to the trash')
    expect(verb({ action: 'update', command: 'issues.SetStatus', changedFields: ['status'] })).toBe('updated the status of')
    expect(verb({ action: 'update', command: 'issues.ClaimIssue', changedFields: ['claim'] })).toBe('claimed')
    expect(verb({ action: 'update', command: 'issues.ReleaseIssue', changedFields: ['claim'] })).toBe('released')
    const choices = { action: 'update', command: 'kb.SetChoicesDone' } as const
    const change = (to: string | null) => [{ field: 'choicesDone', from: null, to: to === null ? null : { text: to } }]
    expect(verb({ ...choices, changedFields: ['choicesDone'], changes: change('Ana') })).toBe('finished choosing on')
    expect(verb({ ...choices, changedFields: ['choicesDone'], changes: change(null) })).toBe('reopened the choices on')
    expect(verb({ action: 'update', command: 'kb.MovePage', changedFields: ['folder'] })).toBe('moved')
    expect(verb({ action: 'update', command: 'history.RestoreVersion', changedFields: ['version'] })).toBe('restored a version of')
    expect(verb({ action: 'update', command: 'x.Y', changedFields: [] })).toBe('updated')
    expect(verb({ action: 'update', command: 'issues.CreateStatus', changedFields: ['statuses'] })).toBe('updated the statuses of')
    expect(verb({ action: 'update', command: 'kb.SetPageTemplate', changedFields: ['template'] })).toBe('updated the template setting of')
    expect(verb({ action: 'update', command: 'history.RestoreItem', changedFields: [] })).toBe('restored from the trash')
  })

  it('turns a range into a since at the minute', () => {
    const now = Date.parse('2026-12-10T12:34:56.789Z')
    expect(sinceOf('24h', now)).toBe('2026-12-09T12:34:00Z')
    expect(sinceOf('', now)).toBeUndefined()
  })
})
