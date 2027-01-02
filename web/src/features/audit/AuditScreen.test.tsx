import { QueryClientProvider } from '@tanstack/react-query'
import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { createQueryClient, sessionQuery } from '../../data/queries'
import { AuditScreen } from './AuditScreen'

vi.mock('@tanstack/react-router', async (original) => ({
  ...await original<object>(),
  useRouterState: ({ select }: { select: (s: object) => unknown }) => select({ location: { pathname: '/settings/audit' } }),
}))

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
})

function setup(fetcher: (url: string) => Promise<Response>, root = true) {
  const qc = createQueryClient()
  vi.stubGlobal('fetch', fetcher)
  qc.setQueryData(sessionQuery.queryKey, { setupRequired: false, user: { id: 'u', username: 'u', root, managesUsers: root, createsOrgs: root } })
  render(<QueryClientProvider client={qc}><AuditScreen /></QueryClientProvider>)
}

it('pages through audit events and identifies the actor and target', async () => {
  const event = { id: '3', actor: 'root', actorKind: 'user', at: '2026-12-13T10:21:48Z', kind: 'role_granted', targetKind: 'workspace', targetId: 'w', username: 'member', role: 'editor' }
  setup(async (url) => {
    if (url === '/api/v1/audit') return Response.json({ events: [event], nextCursor: '3' })
    if (url === '/api/v1/audit?cursor=3') return Response.json({ events: [{ ...event, id: '2', kind: 'user_created' }] })
    return Response.json({}, { status: 400 })
  })
  expect(screen.getByRole('status').textContent).toContain('Loading')
  const row = await screen.findByRole('listitem')
  expect(row.textContent).toContain('Role granted')
  expect(row.textContent).toContain('root')
  expect(row.textContent).toContain('@member · Editor · Workspace w')
  const time = row.querySelector('time')!
  expect(Date.parse(time.dateTime)).toBe(Date.parse(event.at))
  // The exact time, to the second.
  expect(time.textContent).toMatch(/:\d1:48/)
  fireEvent.click(screen.getByRole('button', { name: 'Older' }))
  expect(await screen.findByText('User created')).toBeTruthy()
  expect(document.activeElement).toBe(screen.getByRole('heading', { name: 'Audit log' }))
  fireEvent.click(screen.getByRole('button', { name: 'Newer' }))
  expect(await screen.findByText('Role granted')).toBeTruthy()
})

it('keeps non-root sessions out and handles a server refusal', async () => {
  const read = vi.fn(async () => Response.json({ code: 'not_found' }, { status: 404 }))
  setup(read, false)
  expect(screen.getByRole('alert').textContent).toContain('Only root')
  expect(read).not.toHaveBeenCalled()
  cleanup()
  setup(read)
  expect((await screen.findByRole('alert')).textContent).toContain('Only root')
  expect(read).toHaveBeenCalledOnce()
})

it('retries a failed read and announces the empty log', async () => {
  let attempts = 0
  setup(async () => ++attempts === 1 ? Response.json({ code: 'unavailable' }, { status: 503 }) : Response.json({ events: [] }))
  fireEvent.click(await screen.findByRole('button', { name: 'Retry' }))
  expect(await screen.findByText('No audit events yet.')).toBeTruthy()
})
