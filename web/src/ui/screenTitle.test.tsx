import { cleanup, render } from '@testing-library/react'
import type { ReactNode } from 'react'
import { afterEach, expect, it } from 'vitest'
import { KbContext, type KbCtx } from '../data/kbContext'
import { useScreenTitle } from './screenTitle'

afterEach(cleanup)

function Screen({ name, children }: { name?: string; children?: ReactNode }) {
  useScreenTitle(name)
  return children
}
const inOrg = (name?: string) => (
  <KbContext.Provider value={{ org: { name: 'Acme' } } as KbCtx}>
    <Screen name={name} />
  </KbContext.Provider>
)

it('names what is open, then the organization, and follows a rename', () => {
  document.title = 'Nucleus'
  const { rerender, unmount } = render(inOrg())
  expect(document.title).toBe('Nucleus')
  rerender(inOrg('Plan'))
  expect(document.title).toBe('Plan · Acme')
  rerender(inOrg('Plan B'))
  expect(document.title).toBe('Plan B · Acme')
  unmount()
  expect(document.title).toBe('Nucleus')
})

it('ends with the product outside an organization', () => {
  render(<Screen name="Sign in" />)
  expect(document.title).toBe('Sign in · Nucleus')
})

it('leaves the tab to the part of the screen that names it', () => {
  const { rerender } = render(<Screen name="Plan" />)
  rerender(<Screen><Screen name="Not found" /></Screen>)
  expect(document.title).toBe('Not found · Nucleus')
})
