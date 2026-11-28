import { QueryClientProvider } from '@tanstack/react-query'
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { createQueryClient, sessionQuery } from '../../data/queries'
import { pointerFocusKey } from '../../data/preferences'
import { AccessibilityScreen } from './AccessibilityScreen'

afterEach(() => { cleanup(); vi.unstubAllGlobals() })

function setup(fetcher: (url: string) => Promise<Response>) {
  vi.stubGlobal('fetch', vi.fn(fetcher))
  const qc = createQueryClient()
  qc.setQueryData(sessionQuery.queryKey, { setupRequired: false, user: { id: 'u', username: 'u', root: false } })
  qc.setQueryData(pointerFocusKey('u'), { enabled: false })
  render(<QueryClientProvider client={qc}><AccessibilityScreen /></QueryClientProvider>)
  return qc
}

it('does not let an earlier read replace a successful save', async () => {
  let release!: (response: Response) => void
  const qc = setup((url) => url.includes('/cmd/') ? Promise.resolve(Response.json({ result: { enabled: true } })) : new Promise((resolve) => { release = resolve }))
  await screen.findByRole('checkbox')
  fireEvent.click(screen.getByRole('checkbox'))
  await waitFor(() => expect(qc.getQueryData(pointerFocusKey('u'))).toEqual({ enabled: true }))
  release(Response.json({ enabled: false }))
  await new Promise((resolve) => setTimeout(resolve, 0))
  expect(qc.getQueryData(pointerFocusKey('u'))).toEqual({ enabled: true })
})

it('hides the unconfirmed value when save and recovery read both fail', async () => {
  let fail = false
  setup(() => Promise.resolve(fail ? Response.json({ code: 'unavailable' }, { status: 503 }) : Response.json({ enabled: false })))
  await screen.findByRole('checkbox')
  fail = true
  fireEvent.click(screen.getByRole('checkbox'))
  expect(await screen.findByText(/preference couldn’t be loaded/)).toBeTruthy()
  expect(screen.queryByRole('checkbox')).toBeNull()
  expect(screen.getByText(/Couldn’t save/)).toBeTruthy()
})
