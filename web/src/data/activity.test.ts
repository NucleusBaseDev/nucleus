import { describe, expect, it } from 'vitest'
import { actorName, sinceOf } from './activity'

describe('activity words', () => {
  it('names the actor without the agent client', () => {
    expect(actorName({ actorLabel: 'Vipin (Claude Code)', actorKind: 'agent', client: 'Claude Code' })).toBe('Vipin')
    expect(actorName({ actorLabel: 'Vipin', actorKind: 'user' })).toBe('Vipin')
  })

  it('turns a range into a since at the minute', () => {
    const now = Date.parse('2026-12-10T12:34:56.789Z')
    expect(sinceOf('24h', now)).toBe('2026-12-09T12:34:00Z')
    expect(sinceOf('', now)).toBeUndefined()
  })
})
