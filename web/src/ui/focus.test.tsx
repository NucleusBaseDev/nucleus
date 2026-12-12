import { cleanup, render, screen } from '@testing-library/react'
import { useRef } from 'react'
import { afterEach, expect, it } from 'vitest'
import { requestHeadingFocus, useHeadingFocus, useInitialHeadingFocus } from './focus'

afterEach(cleanup)

function Today({ revision }: { revision: number }) {
  const heading = useRef<HTMLHeadingElement>(null)
  useInitialHeadingFocus(heading)
  return <h1 ref={heading} tabIndex={-1}>Today {revision}</h1>
}
function Destination() {
  const heading = useRef<HTMLHeadingElement>(null)
  useHeadingFocus(heading)
  return <h1 ref={heading} tabIndex={-1}>Activity</h1>
}

it('keeps a navigation handoff for the destination when Today rerenders', () => {
  const view = render(<Today revision={1} />)
  requestHeadingFocus()
  view.rerender(<Today revision={2} />)
  expect(document.activeElement).not.toBe(screen.getByRole('heading', { name: 'Today 2' }))
  view.rerender(<Destination />)
  expect(document.activeElement).toBe(screen.getByRole('heading', { name: 'Activity' }))
})
