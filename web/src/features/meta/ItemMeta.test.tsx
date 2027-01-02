import { QueryClientProvider } from '@tanstack/react-query'
import { cleanup, render, screen } from '@testing-library/react'
import { afterEach, describe, expect, it } from 'vitest'
import { createQueryClient, sessionQuery } from '../../data/queries'
import { formatLongMoment, formatMoment } from '../../ui/dates'
import { ItemMeta } from './ItemMeta'

afterEach(cleanup)

const created = '2026-11-01T08:05:30.123456789Z'
const updated = '2026-11-02T21:45:10.000000000Z'
/** As DateText writes it: how long ago, then the full date for a screen reader. */
const format = (iso: string) => `${formatMoment(new Date(iso))}, ${formatLongMoment(new Date(iso))}`

function show(row: Parameters<typeof ItemMeta>[0]['row'], counts?: Parameters<typeof ItemMeta>[0]['counts']) {
  const qc = createQueryClient()
  qc.setQueryData(sessionQuery.queryKey, { setupRequired: false, user: { id: 'me', username: 'vipin', root: false, managesUsers: false, createsOrgs: false } })
  render(
    <QueryClientProvider client={qc}>
      <ItemMeta row={row} counts={counts} testId="meta" />
    </QueryClientProvider>,
  )
  return screen.queryByTestId('meta')
}

describe('the item meta line', () => {
  it('shows when it was created and updated, and by whom, with full dates the keyboard can reach', () => {
    const meta = show({ createdBy: 'me', createdAt: created, updatedAt: updated })!
    expect(meta.textContent).toBe(`Created ${format(created)} · @vipin · Updated ${format(updated)}`)
    expect(meta.textContent).not.toContain(':30')
    expect([...meta.querySelectorAll('time')].map((t) => t.tabIndex)).toEqual([0, 0])
    expect([...meta.querySelectorAll('time')].map((t) => t.getAttribute('datetime'))).toEqual(['2026-11-01T08:05:30.123Z', '2026-11-02T21:45:10.000Z'])
  })

  it('does not name another author', () => {
    expect(show({ createdBy: 'other', createdAt: created })!.textContent).toBe(`Created ${format(created)} · someone`)
  })

  it('leaves out what is not there', () => {
    expect(show({ updatedAt: updated })!.textContent).toBe(`Updated ${format(updated)}`)
  })

  it('ends with the sub-issues and linked pages, when there are any', () => {
    const line = (counts: { subIssues?: number; pages?: number }) => {
      cleanup()
      return show({ updatedAt: updated }, counts)!.textContent
    }
    expect(line({ subIssues: 3, pages: 1 })).toBe(`Updated ${format(updated)} · 3 sub-issues · 1 linked page`)
    expect(line({ subIssues: 1, pages: 2 })).toBe(`Updated ${format(updated)} · 1 sub-issue · 2 linked pages`)
    expect(line({ subIssues: 0, pages: 0 })).toBe(`Updated ${format(updated)}`)
    expect(line({})).toBe(`Updated ${format(updated)}`)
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
