import type { Locator, Page } from '@playwright/test'
import { activate, expect } from './test.ts'

// The app's own select and date (web/src/ui), on the computer and on the phone,
// where they are the phone's own behind the same look.

const isNative = (control: Locator) => control.evaluate((el) => el.matches('select, input'))

/** Chooses the option with these words in a Select. A long list is searched. */
export async function choose(control: Locator, option: string) {
  if (await isNative(control)) {
    await control.selectOption({ label: option })
    return
  }
  await activate(control)
  const page = control.page()
  const search = page.getByRole('dialog').getByPlaceholder('Search')
  const choice = page.getByRole('option', { name: option, exact: true })
  await expect(choice).toBeAttached()
  if (await search.count()) await search.fill(option)
  await activate(choice)
  await expect(choice).toHaveCount(0)
}

/** What a Select shows as chosen. */
export async function expectChosen(control: Locator, option: string) {
  if (await isNative(control)) await expect(control.locator('option:checked')).toHaveText(option)
  else await expect(control).toHaveText(option)
}

/** Chooses a day in the open month: the one that has the focus moves there by month. */
export async function chooseDay(page: Page, date: string) {
  const day = page.locator(`[data-date="${date}"]`)
  const shown = page.locator('[data-date][tabindex="0"]')
  await expect(shown).toBeFocused()
  const months = (d: string) => Number(d.slice(0, 4)) * 12 + Number(d.slice(5, 7))
  const away = months(date) - months((await shown.getAttribute('data-date'))!)
  for (let i = 0; i < Math.abs(away); i++) await page.keyboard.press(away > 0 ? 'PageDown' : 'PageUp')
  await activate(day)
}
