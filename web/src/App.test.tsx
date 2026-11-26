import { createMemoryHistory } from '@tanstack/react-router'
import { cleanup, render, screen } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { App } from './App'
import { createAppRouter } from './router'

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
})

function renderAt(path: string) {
  window.scrollTo = () => {}
  vi.stubGlobal('fetch', vi.fn(async () => Response.json({ status: 'ok' })))
  const router = createAppRouter(createMemoryHistory({ initialEntries: [path] }))
  render(<App router={router} />)
}

describe('App shell', () => {
  it('renders the shell and server health', async () => {
    renderAt('/')
    expect(await screen.findByRole('heading', { name: 'Nucleus' })).toBeTruthy()
    expect((await screen.findByText('ok')).dataset.testid).toBe('server-status')
  })

  it('routes deep links', async () => {
    renderAt('/o/x/page/y')
    expect((await screen.findByTestId('route')).textContent).toBe('Page y in organization x')
  })
})
