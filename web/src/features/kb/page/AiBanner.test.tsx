import { cleanup, render, screen } from '@testing-library/react'
import { afterEach, describe, expect, it } from 'vitest'
import type { AINoteJSON } from '../../../data/client'
import { formatLongMoment, formatMoment } from '../../../ui/dates'
import { AiBanner } from './AiBanner'

afterEach(cleanup)

const SAYS = 'Only AI is expected to change this page.'
const at = '2026-11-01T08:05:30.123456789Z'
const when = `${formatMoment(new Date(at))}, ${formatLongMoment(new Date(at))}`

function show(facts?: AINoteJSON, phone = false) {
  render(<AiBanner phone={phone} facts={facts} />)
  return screen.getByRole('note')
}

describe('the AI banner', () => {
  it.each<[string, AINoteJSON | undefined, string]>([
    ['both facts', { taggedBy: 'vera', lastEditAt: at }, `Tagged by vera · last AI edit ${when}`],
    ['who tagged it only', { taggedBy: 'vera (Claude Code)' }, 'Tagged by vera (Claude Code)'],
    ['the last edit only', { lastEditAt: at }, `Last AI edit ${when}`],
    ['neither', {}, ''],
    ['nothing from the server', undefined, ''],
  ])('says %s', (_, facts, note) => {
    const banner = show(facts)
    expect(banner.textContent).toBe(SAYS + note)
    expect(screen.queryAllByTestId('ai-facts')).toHaveLength(note ? 1 : 0)
    expect(banner.closest('[aria-live], [role=status], [role=alert]')).toBeNull()
  })

  it('is the sentence alone on the phone', () => {
    expect(show({ taggedBy: 'vera', lastEditAt: at }, true).textContent).toBe(SAYS)
  })
})
