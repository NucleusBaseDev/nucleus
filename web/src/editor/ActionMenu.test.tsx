// @vitest-environment jsdom
import { cleanup, render, screen } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { ActionMenu } from './ActionMenu'

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
})

it('has its first item focused as soon as the menu is there (FEN-200)', async () => {
  render(<ActionMenu label="Block actions" actions={() => [{ label: 'Move up', onSelect: () => {} }, { label: 'Delete', onSelect: () => {} }]}>⋮</ActionMenu>)
  // Without act(), which would run the effects React leaves for after the menu is drawn.
  vi.stubGlobal('IS_REACT_ACT_ENVIRONMENT', false)
  const focused = new Promise<string | null | undefined>((resolve) => {
    const seen = new MutationObserver(() => {
      if (!document.querySelector('[role="menu"]')) return
      seen.disconnect()
      resolve(document.activeElement?.textContent)
    })
    seen.observe(document.body, { childList: true, subtree: true })
  })
  // Shift+F10 in the editor.
  screen.getByRole('button', { name: 'Block actions' }).closest('[data-action-menu]')!.dispatchEvent(new Event('nucleus-open-menu'))
  expect(await focused).toBe('Move up')
})
