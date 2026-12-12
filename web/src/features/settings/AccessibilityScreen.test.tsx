import { QueryClientProvider } from '@tanstack/react-query'
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { createQueryClient, sessionQuery } from '../../data/queries'
import { pointerFocusKey, singleKeyShortcutsKey } from '../../data/preferences'
import { AccessibilityScreen } from './AccessibilityScreen'

afterEach(() => { cleanup(); vi.unstubAllGlobals() })

function setup(fetcher: (url: string, init?: RequestInit) => Promise<Response>) {
  vi.stubGlobal('fetch', vi.fn(fetcher))
  const qc = createQueryClient()
  qc.setQueryData(sessionQuery.queryKey, { setupRequired: false, user: { id: 'u', username: 'u', root: false } })
  qc.setQueryData(pointerFocusKey('u'), { enabled: false })
  qc.setQueryData(singleKeyShortcutsKey('u'), { enabled: true })
  render(<QueryClientProvider client={qc}><AccessibilityScreen /></QueryClientProvider>)
  return qc
}

it('does not let an earlier read replace a successful save', async () => {
  let release!: (response: Response) => void
  const qc = setup((url) => url.includes('/cmd/') ? Promise.resolve(Response.json({ result: { enabled: true } })) : url.includes('single-key') ? Promise.resolve(Response.json({ enabled: true })) : new Promise((resolve) => { release = resolve }))
  await screen.findByRole('checkbox', { name: /focus highlighting/ })
  fireEvent.click(screen.getByRole('checkbox', { name: /focus highlighting/ }))
  await waitFor(() => expect(qc.getQueryData(pointerFocusKey('u'))).toEqual({ enabled: true }))
  release(Response.json({ enabled: false }))
  await new Promise((resolve) => setTimeout(resolve, 0))
  expect(qc.getQueryData(pointerFocusKey('u'))).toEqual({ enabled: true })
})

it('hides the unconfirmed value when save and recovery read both fail', async () => {
  let fail = false
  setup(() => Promise.resolve(fail ? Response.json({ code: 'unavailable' }, { status: 503 }) : Response.json({ enabled: false })))
  await screen.findByRole('checkbox', { name: /focus highlighting/ })
  fail = true
  fireEvent.click(screen.getByRole('checkbox', { name: /focus highlighting/ }))
  expect(await screen.findByText(/preference couldn’t be loaded/)).toBeTruthy()
  expect(screen.queryByRole('checkbox', { name: /focus highlighting/ })).toBeNull()
  expect(screen.getByText(/Couldn’t save/)).toBeTruthy()
})

it('saves the single-key shortcut switch, on by default, apart from pointer focus', async () => {
  const sent: { url: string; body: string }[] = []
  const qc = setup(async (url: string, init?: RequestInit) => {
    sent.push({ url, body: String(init?.body ?? '') })
    if (url.includes('/cmd/')) return Response.json({ result: { enabled: false } })
    return Response.json({ enabled: url.includes('single-key') })
  })
  const box = await screen.findByRole('checkbox', { name: 'Single-key shortcuts' })
  expect((box as HTMLInputElement).checked).toBe(true)
  fireEvent.click(box)
  await waitFor(() => expect(qc.getQueryData(singleKeyShortcutsKey('u'))).toEqual({ enabled: false }))
  expect(sent.some((r) => r.url.endsWith('/cmd/settings.SetSingleKeyShortcuts') && r.body.includes('"enabled":false'))).toBe(true)
  expect(qc.getQueryData(pointerFocusKey('u'))).toEqual({ enabled: false })
})
