import type { Locator, Page } from '@playwright/test'
import { expect } from './test.ts'

export const dot = (page: Page) => page.getByTestId('focus-dot')

/** Two frames on: the dot has caught up with whatever just happened. */
export const settled = (page: Page) => page.evaluate(() => new Promise<void>((done) => requestAnimationFrame(() => requestAnimationFrame(() => done()))))

export async function noDot(page: Page) {
  await settled(page)
  await expect(dot(page)).toBeHidden()
}

/**
 * The dot hangs just left of the control, level with its middle or its first
 * line; on a menu item's edge; or under a control a neighbour crowds.
 */
export async function dotBeside(page: Page, control: Locator, where: 'left' | 'edge' | 'under' = 'left') {
  await expect(dot(page)).toBeVisible()
  await expect
    .poll(async () => {
      const [d, c] = [(await dot(page).boundingBox())!, (await control.boundingBox())!]
      const level = c.height > 64 ? c.y + 16 : c.y + c.height / 2
      const [x, y] = where === 'under' ? [c.x + c.width / 2, c.y + c.height + 4] : [where === 'edge' ? c.x : c.x - 8, level]
      // How far off its place the dot is; controls may sit on half pixels.
      return Math.max(Math.abs(d.x + d.width / 2 - x), Math.abs(d.y + d.height / 2 - y))
    })
    .toBeLessThanOrEqual(1.5)
}

/** What is drawn around the focused element and everything it sits in: no outline at all. */
export const outlines = (page: Page) =>
  page.evaluate(() => {
    const found: string[] = []
    for (let el = document.activeElement; el; el = el.parentElement) {
      const s = getComputedStyle(el)
      if (s.outlineStyle !== 'none' && s.outlineWidth !== '0px') found.push(`${el.tagName}.${el.className} ${s.outlineStyle}`)
    }
    return found
  })
