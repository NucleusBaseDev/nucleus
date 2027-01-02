import { QueryClientProvider } from '@tanstack/react-query'
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { createQueryClient, sessionQuery } from '../../data/queries'
import { singleKeyShortcutsKey } from '../../data/preferences'
import { AccessibilityScreen } from './AccessibilityScreen'

vi.mock('@tanstack/react-router', async (original) => ({
  ...await original<object>(),
  useRouterState: ({ select }: { select: (s: object) => unknown }) => select({ location: { pathname: '/settings/accessibility' } }),
}))

afterEach(() => { cleanup(); vi.unstubAllGlobals() })

function setup(fetcher: (url: string, init?: RequestInit) => Promise<Response>) {
  vi.stubGlobal('fetch', vi.fn(fetcher))
  const qc = createQueryClient()
  qc.setQueryData(sessionQuery.queryKey, { setupRequired: false, user: { id: 'u', username: 'u', root: false, managesUsers: false, createsOrgs: false } })
  qc.setQueryData(singleKeyShortcutsKey('u'), { enabled: true })
  render(<QueryClientProvider client={qc}><AccessibilityScreen /></QueryClientProvider>)
  return qc
}

it('does not let an earlier read replace a successful save', async () => {
  let release!: (response: Response) => void
  const qc = setup((url) => url.includes('/cmd/') ? Promise.resolve(Response.json({ result: { enabled: false } })) : new Promise((resolve) => { release = resolve }))
  fireEvent.click(await screen.findByRole('switch', { name: 'Single-key shortcuts' }))
  await waitFor(() => expect(qc.getQueryData(singleKeyShortcutsKey('u'))).toEqual({ enabled: false }))
  release(Response.json({ enabled: true }))
  await new Promise((resolve) => setTimeout(resolve, 0))
  expect(qc.getQueryData(singleKeyShortcutsKey('u'))).toEqual({ enabled: false })
})

it('hides the unconfirmed value when save and recovery read both fail', async () => {
  let fail = false
  setup(() => Promise.resolve(fail ? Response.json({ code: 'unavailable' }, { status: 503 }) : Response.json({ enabled: false })))
  await screen.findByRole('switch', { name: 'Single-key shortcuts' })
  fail = true
  fireEvent.click(screen.getByRole('switch', { name: 'Single-key shortcuts' }))
  expect(await screen.findByText(/preference couldn’t be loaded/)).toBeTruthy()
  expect(screen.queryByRole('switch', { name: 'Single-key shortcuts' })).toBeNull()
  expect(screen.getByText(/Couldn’t save/)).toBeTruthy()
})

it('saves the single-key shortcut switch, on by default', async () => {
  const sent: { url: string; body: string }[] = []
  const qc = setup(async (url: string, init?: RequestInit) => {
    sent.push({ url, body: String(init?.body ?? '') })
    if (url.includes('/cmd/')) return Response.json({ result: { enabled: false } })
    return Response.json({ enabled: url.includes('single-key') })
  })
  const box = await screen.findByRole('switch', { name: 'Single-key shortcuts' })
  expect(box.getAttribute('aria-checked')).toBe('true')
  fireEvent.click(box)
  await waitFor(() => expect(qc.getQueryData(singleKeyShortcutsKey('u'))).toEqual({ enabled: false }))
  expect(sent.some((r) => r.url.endsWith('/cmd/settings.SetSingleKeyShortcuts') && r.body.includes('"enabled":false'))).toBe(true)
  expect(screen.getAllByRole('switch')).toHaveLength(1)
})
