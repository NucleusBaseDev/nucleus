import { v7 as uuidv7 } from 'uuid'
import { ROOT_PASSWORD, expect, signInForm, routedTest } from './fresh-server.ts'
import { cmd, firstOrg } from './kb-helpers.ts'

// FEN-80, BEN-52 (FR-55, WCAG 2.1.4): `?` lists the shortcuts, grouped by
// screen; the personal Single-key shortcuts switch on the Accessibility page
// turns the character keys off (the list marks them), keeps ⌘K and the
// palette, and is saved for the user. A fresh server, so the switch can't
// reach other specs' user. Keyboard-only: the phone has none.

routedTest.skip(({ viewport }) => (viewport?.width ?? 1000) < 600, 'shortcuts need a keyboard')

routedTest('? lists the shortcuts; the switch turns single keys off and on', async ({ page, freshRoot }) => {
  const base = freshRoot.baseURL
  await page.goto(base + '/login')
  await signInForm(page, ROOT_PASSWORD)
  await expect(page.getByRole('heading', { name: 'No organization yet' })).toBeVisible({ timeout: 10_000 })
  const orgId = uuidv7()
  await cmd(page.request, 'org.CreateOrg', { orgId, name: 'Keys space' }, base)
  const org = await firstOrg(page.request, base)
  await cmd(page.request, 'issues.CreateProject', { orgId, projectId: uuidv7(), workspaceId: org.wsId, name: 'Keys', keyPrefix: 'KEY' }, base)

  const list = page.getByTestId('shortcut-list')
  const quickAdd = page.getByTestId('quick-add')
  await page.goto(`${base}/o/${orgId}/p/KEY`)
  await expect(page.getByTestId('project')).toBeVisible()
  await expect(quickAdd).toHaveAttribute('aria-keyshortcuts', 'C')

  // On by default: ? opens the list, grouped by screen; C focuses the quick add.
  await page.keyboard.press('?')
  await expect(list).toBeVisible()
  await expect(list.getByRole('heading', { name: 'Issue list', exact: true })).toBeVisible()
  await expect(list.getByTestId('shortcut-note')).toContainText('never fire while you type')
  await expect(list.locator('[data-off]')).toHaveCount(0)
  await page.keyboard.press('Escape')
  await expect(list).toHaveCount(0)
  await page.keyboard.press('c')
  await expect(quickAdd).toBeFocused()
  // Typing ? in a field is text.
  await page.keyboard.type('Why?')
  await expect(quickAdd).toHaveValue('Why?')
  await expect(list).toHaveCount(0)
  await quickAdd.fill('')
  await quickAdd.blur()

  // Turn them off on the Accessibility page; the choice is saved.
  await page.goto(`${base}/settings/accessibility?org=${orgId}`)
  const choice = page.getByRole('checkbox', { name: 'Single-key shortcuts' })
  await expect(choice).toBeChecked()
  await choice.click()
  await expect(choice).not.toBeChecked()
  await page.reload()
  await expect(choice).not.toBeChecked()

  // Off: C, ? and [ do nothing; ⌘K still opens the palette, which runs the same actions.
  // Hold the cold read of the saved preference. The issue list must wait
  // before its character-key bindings can be used (FEN-159).
  let release!: () => void
  let requested!: () => void
  const held = new Promise<void>((resolve) => { release = resolve })
  const reading = new Promise<void>((resolve) => { requested = resolve })
  await page.route('**/api/v1/settings/single-key-shortcuts', async (route) => {
    requested()
    await held
    await route.continue()
  })
  try {
    await page.goto(`${base}/o/${orgId}/p/KEY`)
    await reading
    await expect(page.getByTestId('branded-loader')).toBeVisible()
    await expect(page.getByRole('navigation', { name: 'Workspace' })).toHaveCount(0)
    await expect(page.getByTestId('project')).toHaveCount(0)
    await page.keyboard.press('c')
  } finally {
    release()
  }
  await expect(page.getByTestId('project')).toBeVisible()
  await page.unroute('**/api/v1/settings/single-key-shortcuts')
  await expect(quickAdd).not.toHaveAttribute('aria-keyshortcuts')
  await expect(page.getByTestId('quick-add-caps').locator('kbd')).toHaveText(['↵'])
  await expect(page.getByRole('button', { name: 'Hide navigation' })).not.toHaveAttribute('aria-keyshortcuts')
  await expect(quickAdd).not.toBeFocused()
  await page.keyboard.press('c')
  await expect(quickAdd).not.toBeFocused()
  await page.keyboard.press('?')
  await page.keyboard.press('[')
  await expect(list).toHaveCount(0)
  await expect(page.getByRole('button', { name: 'Hide navigation' })).toBeVisible()
  await page.keyboard.press('ControlOrMeta+k')
  await page.getByTestId('palette-input').fill('>add an issue')
  const addCommand = page.getByTestId('palette-command').filter({ hasText: 'Add an issue' })
  await expect(addCommand).toBeVisible()
  await expect(addCommand.locator('kbd')).toHaveCount(0)
  await page.keyboard.press('Enter')
  await expect(quickAdd).toBeFocused()
  await quickAdd.blur()

  // The list, from the palette, marks the keys that are off; the arrows and ⌘ shortcuts stay.
  await page.keyboard.press('ControlOrMeta+k')
  await page.getByTestId('palette-input').fill('>shortcuts')
  await page.keyboard.press('Enter')
  await expect(list).toBeVisible()
  await expect(list.getByTestId('shortcut-note')).toContainText('Single-key shortcuts are off')
  await expect(list.getByTestId('shortcut-list.add')).toHaveAttribute('data-off', 'true')
  await expect(list.getByTestId('shortcut-list.add')).toContainText('Off')
  await expect(list.getByTestId('shortcut-list.next')).not.toHaveAttribute('data-off')
  await expect(list.getByTestId('shortcut-list.next').locator('kbd')).toHaveText(['↓'])
  await expect(list.getByTestId('shortcut-palette.open')).not.toHaveAttribute('data-off')

  // The note's link turns them back on.
  await list.getByRole('link', { name: 'Turn them on' }).click()
  await expect(choice).not.toBeChecked()
  await choice.click()
  await expect(choice).toBeChecked()
  await page.goto(`${base}/o/${orgId}/p/KEY`)
  await expect(quickAdd).toHaveAttribute('aria-keyshortcuts', 'C')
  await expect(page.getByTestId('project')).toBeVisible()
  await page.keyboard.press('c')
  await expect(quickAdd).toBeFocused()
})
