import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { IssueNavigationStatus } from './IssueNavigationStatus'

afterEach(cleanup)

it('explains an issue navigation failure and retries it', () => {
  const retry = vi.fn()
  const view = render(<IssueNavigationStatus failed={false} retry={retry} />)
  expect(screen.getByRole('status').textContent).toContain('Loading issue navigation')
  view.rerender(<IssueNavigationStatus failed retry={retry} />)
  expect(screen.getByRole('alert').textContent).toContain('could not be loaded')
  fireEvent.click(screen.getByRole('button', { name: 'Retry loading issue navigation' }))
  expect(retry).toHaveBeenCalledOnce()
})
