import { describe, expect, it } from 'vitest'
import { atLeast, canFrom, roleFor } from './access'
import type { AccessJSON } from './client'

describe('roleFor', () => {
  const access: AccessJSON = {
    role: 'read_only',
    grants: [
      { resourceKind: 'org', resourceId: 'o', role: 'read_only' },
      { resourceKind: 'workspace', resourceId: 'w1', role: 'editor' },
      { resourceKind: 'project', resourceId: 'p2', role: 'admin' },
      { resourceKind: 'kb', resourceId: 'k3', role: 'editor' },
    ],
  }

  it('takes the highest of the organization role and the grants on the containers', () => {
    expect(roleFor(access, {})).toBe('read_only')
    expect(roleFor(access, { workspaceId: 'w1', kbId: 'k1' })).toBe('editor')
    expect(roleFor(access, { workspaceId: 'w2', projectId: 'p2' })).toBe('admin')
    expect(roleFor(access, { workspaceId: 'w3', kbId: 'k3' })).toBe('editor')
    expect(roleFor(access, { workspaceId: 'w3', projectId: 'p3' })).toBe('read_only')
  })

  it('is none while access is unknown or without any grant', () => {
    expect(roleFor(undefined, { workspaceId: 'w1' })).toBe('none')
    expect(roleFor({ role: 'none', grants: [] }, { workspaceId: 'w1' })).toBe('none')
  })

  it('orders the roles', () => {
    expect(atLeast('admin', 'editor')).toBe(true)
    expect(atLeast('read_only', 'editor')).toBe(false)
    expect(atLeast('none', 'read_only')).toBe(false)
  })
})

describe('canFrom', () => {
  it('is undecided while access loads, never none', () => {
    expect(canFrom({ role: 'none', status: 'loading' }, 'read_only')).toBeUndefined()
    expect(canFrom({ role: 'none', status: 'loading' }, 'editor')).toBeUndefined()
  })

  it('leaves the server to judge when access could not be read', () => {
    expect(canFrom({ role: 'none', status: 'error' }, 'editor')).toBe(true)
  })

  it('answers from the role once access is read', () => {
    expect(canFrom({ role: 'read_only', status: 'ready' }, 'editor')).toBe(false)
    expect(canFrom({ role: 'editor', status: 'ready' }, 'editor')).toBe(true)
    expect(canFrom({ role: 'none', status: 'ready' }, 'read_only')).toBe(false)
  })
})
