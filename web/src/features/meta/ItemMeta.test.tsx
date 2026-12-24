import { QueryClientProvider } from '@tanstack/react-query'
import { cleanup, render, screen } from '@testing-library/react'
import { afterEach, describe, expect, it } from 'vitest'
import { createQueryClient, sessionQuery } from '../../data/queries'
import { ItemMeta } from './ItemMeta'

afterEach(cleanup)

const created = '2026-11-01T08:05:30.123456789Z'
const updated = '2026-11-02T21:45:10.000000000Z'
const format = (iso: string) => new Date(iso).toLocaleString(undefined, { dateStyle: 'medium', timeStyle: 'short' })

function show(row: Parameters<typeof ItemMeta>[0]['row']) {
  const qc = createQueryClient()
  qc.setQueryData(sessionQuery.queryKey, { setupRequired: false, user: { id: 'me', username: 'vipin', root: false, managesUsers: false, createsOrgs: false } })
  render(
    <QueryClientProvider client={qc}>
      <ItemMeta row={row} testId="meta" />
    </QueryClientProvider>,
  )
  return screen.queryByTestId('meta')
}

describe('the item meta line', () => {
  it('shows created time, author and updated time to the minute, in the browser locale', () => {
    const meta = show({ createdBy: 'me', createdAt: created, updatedAt: updated })!
    expect(meta.textContent).toBe(`Created ${format(created)} · @vipin · Updated ${format(updated)}`)
    expect(meta.textContent).not.toContain(':30')
    expect([...meta.querySelectorAll('time')].map((t) => t.getAttribute('datetime'))).toEqual(['2026-11-01T08:05:30.123Z', '2026-11-02T21:45:10.000Z'])
  })

  it('does not name another author', () => {
    expect(show({ createdBy: 'other', createdAt: created })!.textContent).toBe(`Created ${format(created)} · someone`)
  })

  it('leaves out what is not there', () => {
    expect(show({ updatedAt: updated })!.textContent).toBe(`Updated ${format(updated)}`)
  })

  it('omits everything for a create the server has not confirmed or has refused', () => {
    const local = { createdAt: created, updatedAt: created }
    expect(show({ ...local, pending: true })).toBeNull()
    cleanup()
    expect(show({ ...local, failed: 'no' })).toBeNull()
    cleanup()
    expect(show(undefined)).toBeNull()
  })
})
