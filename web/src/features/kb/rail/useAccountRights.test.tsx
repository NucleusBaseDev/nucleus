// @vitest-environment jsdom
import { renderHook } from '@testing-library/react'
import { expect, it, vi } from 'vitest'
import type { AccessJSON } from '../../../data/client'
import { useAccountRights } from './useAccountRights'

const at = vi.hoisted(() => ({ user: {} as object, access: undefined as unknown, pending: false }))
vi.mock('../../../data/access', async (orig) => ({ ...(await orig<typeof import('../../../data/access')>()), useAccess: () => ({ data: at.access }) }))
vi.mock('../../../data/queries', () => ({ useSession: () => ({ data: { user: at.user } }) }))
vi.mock('../../../data/issuesHooks', () => ({ useOrgProjects: () => ({ pending: at.pending, projects: [{ id: 'pr', workspaceId: 'ws', keyPrefix: 'PRJ' }] }) }))
vi.mock('../../../data/kbContext', async (original) => ({ ...(await original<object>()), useKbContext: () => ({ orgId: 'org', org: { workspaces: [] }, ws: { id: 'ws', kbId: 'kb' } }) }))
vi.mock('../../../ui/currentProject', () => ({ useCurrentPrefix: () => 'PRJ' }))

/** The names of what the user may open. */
function rights(role: AccessJSON['role'], grants: Partial<AccessJSON['grants'][number]>[] = [], user: object = {}) {
  at.user = user
  at.access = { role, grants }
  return Object.entries(renderHook(() => useAccountRights()).result.current).filter(([, on]) => on).map(([name]) => name)
}

const LEVELS = ['orgLevel', 'workspaceLevel', 'projectLevel']
it('offers what the role on the organization reaches', () => {
  expect(rights('none')).toEqual([])
  expect(rights('read_only')).toEqual(LEVELS)
  expect(rights('editor')).toEqual(['trash', ...LEVELS])
  expect(rights('admin')).toEqual(['members', 'trash', ...LEVELS])
})

it('offers Overview to a KB-only member once grants and the current project are known', () => {
  at.access = undefined
  expect(renderHook(() => useAccountRights()).result.current.overview).toBe(false)
  const grant = { resourceKind: 'kb', resourceId: 'kb', role: 'read_only' } as const
  at.pending = true
  expect(rights('none', [grant])).toEqual([])
  at.pending = false
  expect(rights('none', [grant])).toEqual(['overview'])
})

it('offers a project only what a grant on it reaches', () => {
  expect(rights('none', [{ resourceKind: 'project', resourceId: 'pr', role: 'read_only' }])).toEqual(['projectLevel'])
  expect(rights('none', [{ resourceKind: 'project', resourceId: 'pr', role: 'admin' }])).toEqual(['members', 'trash', 'projectLevel'])
})

it('offers root everything, and those who manage users the Users screen', () => {
  expect(rights('none', [], { root: true })).toEqual(['users', 'members', 'trash', 'instanceLevel', ...LEVELS])
  expect(rights('none', [], { managesUsers: true })).toEqual(['users'])
})
