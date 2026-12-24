import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { IssueNavigationStatus } from './IssueNavigationStatus'

afterEach(cleanup)

it('explains an initial issue navigation failure and retries the initial query', () => {
  const retryInitial = vi.fn()
  const retryMore = vi.fn()
  render(<IssueNavigationStatus initialError incomplete={false} loadError={false} retryInitial={retryInitial} retryMore={retryMore} />)
  expect(screen.getByRole('alert').textContent).toContain('could not be loaded')
  fireEvent.click(screen.getByRole('button', { name: 'Retry loading issue navigation' }))
  expect(retryInitial).toHaveBeenCalledOnce()
  expect(retryMore).not.toHaveBeenCalled()
})

it('offers the initial retry even when optimistic rows have created an unloaded cache', () => {
  const retryInitial = vi.fn()
  render(<IssueNavigationStatus initialError initialLoaded={false} incomplete loadError={false} retryInitial={retryInitial} retryMore={vi.fn()} />)
  fireEvent.click(screen.getByRole('button', { name: 'Retry loading issue navigation' }))
  expect(retryInitial).toHaveBeenCalledOnce()
})
