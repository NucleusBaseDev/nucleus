import type { Locator, Page } from '@playwright/test'
import { expect } from './test.ts'

export async function focusLine(control: Locator, inset = false) {
  // Radix may still be moving focus. Read all three properties together.
  await expect.poll(() => control.evaluate((el, inside) => {
    const style = getComputedStyle(el)
    const width = parseFloat(style.outlineWidth)
    const offset = parseFloat(style.outlineOffset)
    // Some browsers round both values to device pixels, others just the width.
    return style.outlineStyle === 'solid' && width > 0 && (inside ? offset === -width || offset === -1.5 : offset === 2)
  }, inset)).toBe(true)
}

export async function noLine(page: Page) {
  await expect.poll(() => outlines(page)).toEqual([])
}

export const outlines = (page: Page) =>
  page.evaluate(() => {
    const found: string[] = []
    for (let el = document.activeElement; el; el = el.parentElement) {
      const s = getComputedStyle(el)
      if (s.outlineStyle !== 'none' && s.outlineWidth !== '0px') found.push(`${el.outerHTML.slice(0, 120)} ${s.outlineStyle}`)
    }
    return found
  })
