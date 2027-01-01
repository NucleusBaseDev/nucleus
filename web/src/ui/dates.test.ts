import { afterEach, describe, expect, it } from 'vitest'
import { daysFromToday, formatDate, formatDay, formatDue, formatExact, formatLongDate, formatLongMoment, formatMoment, formatSince, formatSpan, isDate, isOverdue, localDayAfter, localToday, noonOf } from './dates'

const GB = { locale: 'en-GB' }
// Local noon on Friday 11 December 2026.
const now = new Date(2026, 11, 11, 12)

// Set again by name: Node keeps the last zone when the variable is only removed.
const zone = new Intl.DateTimeFormat().resolvedOptions().timeZone
afterEach(() => {
  process.env.TZ = zone
})
/** Runs in a viewer's zone. */
function within(tz: string, run: () => void) {
  process.env.TZ = tz
  expect(new Intl.DateTimeFormat().resolvedOptions().timeZone).toBe(tz)
  run()
}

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

  it.each([
    ['2026-12-11', 'Today'],
    ['2026-12-12', 'Tomorrow'],
    ['2026-12-13', 'Sun'],
    ['2026-12-17', 'Thu'],
    ['2026-12-18', '18 Dec'], // A week on: "Fri" would be today's own name.
    ['2026-12-31', '31 Dec'],
    ['2027-01-01', '1 Jan 2027'],
    ['2026-12-10', 'Yesterday'],
    ['2026-12-09', '2 days ago'],
    ['2026-12-05', '6 days ago'],
    ['2026-12-04', '4 Dec'],
    ['2025-12-11', '11 Dec 2025'],
    ['soon', 'soon'],
  ])('writes %s as %s', (date, text) => {
    expect(formatDue(date, now, GB)).toBe(text)
  })

  it('counts the days of an overdue date however long ago it was', () => {
    expect(formatDue('2026-12-10', now, { late: true })).toBe('Yesterday')
    expect(formatDue('2026-12-04', now, { late: true })).toBe('7 days ago')
    expect(formatDue('2026-11-11', now, { late: true })).toBe('30 days ago')
  })

  it('keeps words and weekdays over the change of year', () => {
    const eve = new Date(2026, 11, 31, 23, 59)
    expect(formatDue('2027-01-01', eve, GB)).toBe('Tomorrow')
    expect(formatDue('2027-01-02', eve, GB)).toBe('Sat')
    expect(formatDue('2027-01-07', eve, GB)).toBe('7 Jan 2027')
    expect(formatDue('2026-12-31', new Date(2027, 0, 1), GB)).toBe('Yesterday')
    expect(formatDue('2026-12-25', new Date(2027, 0, 1), GB)).toBe('25 Dec 2026')
  })

  // The ends of the world's zones: 11 hours behind UTC, and 14 ahead.
  it.each(['Pacific/Pago_Pago', 'Pacific/Kiritimati'])('never shifts a date in %s', (tz) => {
    within(tz, () => {
      for (const at of [new Date(2026, 11, 11, 0, 0), new Date(2026, 11, 11, 23, 59)]) {
        expect(formatDue('2026-12-11', at, GB)).toBe('Today')
        expect(formatDue('2026-12-12', at, GB)).toBe('Tomorrow')
        expect(formatDue('2026-12-13', at, GB)).toBe('Sun')
        expect(formatDue('2026-12-31', at, GB)).toBe('31 Dec')
        expect(formatDate('2027-01-01', at, 'en-US')).toBe('Jan 1, 2027')
        expect(isOverdue('2026-12-10', false, at)).toBe(true)
        expect(isOverdue('2026-12-11', false, at)).toBe(false)
      }
      expect(formatLongDate('2026-12-31', 'en-GB')).toMatch(/^Thursday,? 31 December 2026$/)
    })
  })

  it('writes a day with its weekday, whatever the year', () => {
    expect(formatDay('2026-11-25', 'en-GB')).toBe('Wed 25 November')
    expect(formatDay('2031-01-01', 'en-GB')).toBe('Wed 1 January')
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

describe('moments', () => {
  const local = (day: number, h: number, m = 0, s = 0) => new Date(2026, 11, day, h, m, s)
  it.each<[string, Date, Date, string]>([
    ['the same moment', now, now, 'just now'],
    ['a moment ahead of this clock', local(11, 12, 5), now, 'just now'],
    ['59 seconds', local(11, 11, 59, 1), now, 'just now'],
    ['a minute', local(11, 11, 59), now, '1 min ago'],
    ['59 minutes', local(11, 11, 1), now, '59 min ago'],
    ['an hour', local(11, 11), now, '1 h ago'],
    ['the start of today', local(11, 0), local(11, 23, 59), '23 h ago'],
    ['minutes over midnight', local(10, 23, 58), local(11, 0, 3), '5 min ago'],
    ['an hour over midnight', local(10, 23), local(11, 0), 'Yesterday'],
    ['the start of yesterday', local(10, 0), local(11, 23, 59), 'Yesterday'],
    ['the end of the day before', local(9, 23, 59), local(11, 0), 'Wed'],
    ['six days', local(5, 0), now, 'Sat'],
    ['a week', local(4, 23, 59), now, '4 Dec'],
    ['the start of the year', new Date(2026, 0, 1), now, '1 Jan'],
    ['the year before', new Date(2025, 11, 31, 23, 59), now, '31 Dec 2025'],
    ['yesterday, last year', new Date(2026, 11, 31, 20), new Date(2027, 0, 1, 9), 'Yesterday'],
    ['this week, last year', new Date(2026, 11, 30, 20), new Date(2027, 0, 1, 9), 'Wed'],
    ['a week, last year', new Date(2026, 11, 25, 20), new Date(2027, 0, 1, 9), '25 Dec 2026'],
  ])('writes %s', (_, at, when, text) => {
    expect(formatMoment(at, when, 'en-GB')).toBe(text)
  })

  it("takes the day from the viewer's zone", () => {
    const at = new Date('2026-12-10T22:30:00Z')
    const later = new Date('2026-12-11T01:00:00Z')
    within('America/Los_Angeles', () => expect(formatMoment(at, later, 'en-GB')).toBe('2 h ago'))
    within('Europe/London', () => expect(formatMoment(at, later, 'en-GB')).toBe('Yesterday'))
    within('Asia/Tokyo', () => {
      expect(formatMoment(at, later, 'en-GB')).toBe('2 h ago')
      expect(formatLongMoment(at, GB)).toMatch(/^Friday,? 11 December 2026 at 07:30$/)
    })
  })

  it('never says hours for more than a day, nor Yesterday for today, when the clocks go back', () => {
    within('Europe/London', () => {
      const day = (h: number, m: number) => new Date(2026, 9, 25, h, m)
      expect(formatMoment(day(0, 0), day(22, 59))).toBe('23 h ago')
      expect(formatMoment(day(0, 0), day(23, 30))).toBe('Today')
    })
  })

  it('writes a record to the second, with another year', () => {
    const at = new Date(2026, 11, 12, 14, 5, 33)
    expect(formatExact(at, now, 'en-GB')).toBe('12 Dec, 14:05:33')
    expect(formatExact(at, new Date(2027, 0, 1), 'en-GB')).toBe('12 Dec 2026, 14:05:33')
    expect(formatLongMoment(at, GB)).toMatch(/^Saturday,? 12 December 2026 at 14:05$/)
    expect(formatLongMoment(at, { ...GB, seconds: true })).toMatch(/^Saturday,? 12 December 2026 at 14:05:33$/)
  })
})

describe('a state that lasts', () => {
  const now = new Date('2026-12-31T12:00:00')
  it.each([
    ['9:40', '40 min', '2026-12-31T09:40:00', '2026-12-31T11:20:00'],
    ['yesterday', '26 h', '2026-12-30T23:59:00', '2026-12-30T10:00:00'],
    ['Mon', '3 days', '2026-12-28T09:00:00', '2026-12-28T09:00:00'],
    ['12 Dec', '1 min', '2026-12-12T09:00:00', '2026-12-31T12:00:30'],
  ])('since %s, for %s', (since, span, began, lasted) => {
    expect(formatSince(new Date(began), now, 'en-GB').replace(/^0/, '')).toBe(since)
    expect(formatSpan(new Date(lasted), now)).toBe(span)
  })
})
