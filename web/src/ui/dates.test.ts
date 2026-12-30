import { describe, expect, it } from 'vitest'
import { daysFromToday, formatDate, formatDay, formatDue, isDate, isOverdue, localDayAfter, localToday, noonOf } from './dates'

// Local noon on 11 December 2026.
const now = new Date(2026, 11, 11, 12)

describe('due dates', () => {
  it('reads only real YYYY-MM-DD calendar dates', () => {
    expect(isDate('2028-02-29')).toBe(true)
    for (const bad of ['2026-02-30', '2027-02-29', '31/12/2026', '2026-1-5', '2026-12-31T00:00:00Z', '']) expect(isDate(bad)).toBe(false)
  })

  it('takes today from the local date', () => {
    expect(localToday(now)).toBe('2026-12-11')
    expect(localDayAfter(1, now)).toBe('2026-12-12')
    expect(localDayAfter(21, now)).toBe('2027-01-01')
    expect(daysFromToday('2026-12-09', now)).toBe(-2)
  })

  it('never shifts a date with the time zone', () => {
    expect(formatDate('2026-12-31', now, 'en-GB')).toBe('31 Dec')
    expect(formatDate('2027-01-01', now, 'en-US')).toBe('Jan 1, 2027')
  })

  it('writes near and overdue dates relatively', () => {
    expect(formatDue('2026-12-11', now)).toBe('Today')
    expect(formatDue('2026-12-12', now)).toBe('Tomorrow')
    expect(formatDue('2026-12-10', now)).toBe('Yesterday')
    expect(formatDue('2026-12-08', now)).toBe('3 days ago')
    expect(formatDue('2026-12-20', now, 'en-GB')).toBe('20 Dec')
  })

  it('writes a day with its weekday, whatever the year', () => {
    expect(formatDay('2026-11-25', 'en-GB')).toBe('Wed · 25 Nov')
    expect(formatDay('2031-01-01', 'en-GB')).toBe('Wed · 1 Jan')
  })

  it('writes dates against a day the server names', () => {
    expect(localToday(noonOf('2026-11-25'))).toBe('2026-11-25')
    expect(formatDue('2026-11-23', noonOf('2026-11-25'))).toBe('2 days ago')
  })

  it('marks overdue only before today and never when done', () => {
    expect(isOverdue('2026-12-10', false, now)).toBe(true)
    expect(isOverdue('2026-12-11', false, now)).toBe(false)
    expect(isOverdue('2026-12-10', true, now)).toBe(false)
    expect(isOverdue('', false, now)).toBe(false)
  })
})
