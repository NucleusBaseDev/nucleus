import { expect, it } from 'vitest'
import { issueLine, pageLine } from './agentLine'

const issue = { id: 'i1', key: 'FEN-260', title: 'Use the full width' }

it('names an issue, a page and a heading, each with its link', () => {
  expect(issueLine(issue)).toBe('FEN-260: Use the full width (nucleus://issue/i1)')
  expect(issueLine(issue, { id: 'h1', text: 'Goal' })).toBe('FEN-260: Use the full width, section "Goal" (nucleus://issue/i1#h1)')
  expect(pageLine({ id: 'p1', name: 'Build order' })).toBe('Build order (nucleus://page/p1)')
  expect(pageLine({ id: 'p1', name: 'Build order' }, { id: 'h1', text: 'Start now' })).toBe('Build order, section "Start now" (nucleus://page/p1#h1)')
})

it('stays one line, and keeps brackets and quotes as they are', () => {
  expect(pageLine({ id: 'p1', name: ' Plan [v1]\r\n(old)\u2028draft\t' }, { id: 'h1', text: 'The "best"\u001b[31m way' })).toBe('Plan [v1] (old) draft, section "The "best" [31m way" (nucleus://page/p1#h1)')
})
