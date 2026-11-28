import { afterEach, expect, it, vi } from 'vitest'
import { command, onUnauthenticated, setCsrfToken } from './client'
import { createQueryClient, sessionQuery, signIn, signOut } from './queries'

afterEach(() => { vi.unstubAllGlobals(); onUnauthenticated(undefined); setCsrfToken(undefined) })

it.each(['sign in', 'sign out'])('ignores a late session read after %s', async (transition) => {
  let release!: (response: Response) => void
  let header: string | undefined
  vi.stubGlobal('fetch', vi.fn((url: string, init?: RequestInit) => {
    if (url === '/api/v1/session') return new Promise<Response>((resolve) => { release = resolve })
    if (url.endsWith('org.SignIn')) return Promise.resolve(Response.json({ result: {}, session: { setupRequired: false, user: { id: 'new', username: 'new', root: false }, csrfToken: 'new-token' } }))
    if (url.endsWith('org.SignOut')) return Promise.resolve(Response.json({ result: {} }))
    header = (init?.headers as Record<string, string> | undefined)?.['X-CSRF-Token']
    return Promise.resolve(Response.json({ result: {} }))
  }))
  const qc = createQueryClient()
  const pending = qc.fetchQuery(sessionQuery).catch(() => undefined)
  if (transition === 'sign in') await signIn(qc, 'new', 'password')
  else { setCsrfToken('old-token'); await signOut(qc) }
  release(Response.json({ setupRequired: false, user: { id: 'old' }, csrfToken: 'stale-token' }))
  await pending
  await new Promise((resolve) => setTimeout(resolve, 0))
  expect(qc.getQueryData(sessionQuery.queryKey)).toEqual(transition === 'sign in'
    ? { setupRequired: false, user: { id: 'new', username: 'new', root: false }, csrfToken: 'new-token' }
    : { setupRequired: false })
  await command('test.Write', {})
  expect(header).toBe(transition === 'sign in' ? 'new-token' : undefined)
})


it('does not treat a cancelled stale unauthorized session read as a new sign-out', async () => {
  let release!: (response: Response) => void
  const expired = vi.fn()
  onUnauthenticated(expired)
  vi.stubGlobal('fetch', vi.fn((url: string) => url === '/api/v1/session'
    ? new Promise<Response>((resolve) => { release = resolve })
    : Promise.resolve(Response.json({ result: {}, session: { setupRequired: false, user: { id: 'new' }, csrfToken: 'new-token' } }))))
  const qc = createQueryClient()
  const pending = qc.fetchQuery(sessionQuery).catch(() => undefined)
  await signIn(qc, 'new', 'password')
  release(Response.json({ code: 'unauthenticated' }, { status: 401 }))
  await pending
  await new Promise((resolve) => setTimeout(resolve, 0))
  expect(expired).not.toHaveBeenCalled()
})
