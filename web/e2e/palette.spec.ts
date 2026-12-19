import { v7 as uuidv7 } from 'uuid'
import { expect, test } from './test.ts'
import { cmd, enterEdit, isolatedOrg, uniq } from './kb-helpers.ts'

// FEN-79 (FR-54, FR-55): the command palette. ⌘K / Ctrl-K opens it from
// anywhere, the editor included; titles and keys match at once, full-text
// results follow, commands come after; a leading `>` lists commands only;
// Enter opens or runs the active row; Esc closes and focus returns.
// Keyboard-only: the phone has no ⌘K.

test.skip(({ viewport }) => (viewport?.width ?? 1000) < 600, 'the palette opens from a keyboard')

test('the palette finds items, runs commands and returns focus', async ({ page }) => {
  const org = await isolatedOrg(page.request, 'Palette results')
  const word = uniq('quillon').toLowerCase().replace(/[^a-z0-9]/g, '')
  const prefix = ('P' + Math.random().toString(36).slice(2, 6)).toUpperCase().replace(/[^A-Z0-9]/g, 'X')
  const projectId = uuidv7()
  await cmd(page.request, 'issues.CreateProject', { orgId: org.orgId, projectId, workspaceId: org.wsId, name: `Palette ${prefix}`, keyPrefix: prefix })
  await cmd(page.request, 'issues.CreateIssue', { orgId: org.orgId, issueId: uuidv7(), projectId, title: `Polish the ${word} rail` })
  await cmd(page.request, 'issues.CreateIssue', { orgId: org.orgId, issueId: uuidv7(), projectId, title: 'Sweep the deck', markdown: `Stow the ${word} ropes.` })
  await cmd(page.request, 'kb.CreatePage', { orgId: org.orgId, pageId: uuidv7(), folderId: org.homeId, name: `${word} guide` })

  await page.goto(`/o/${org.orgId}/p/${prefix}`)
  await expect(page.getByTestId('project')).toBeVisible()
  await expect(page.getByTestId('issue-row')).toHaveCount(2)
  const palette = page.getByTestId('palette')
  const input = page.getByTestId('palette-input')
  const items = palette.locator('[role="option"][data-testid^="palette-item"]')
  const commands = page.getByTestId('palette-command')

  // Opens on ⌘K / Ctrl-K with the commands listed; the same keys close it.
  await page.keyboard.press('ControlOrMeta+k')
  await expect(palette).toBeVisible()
  await expect(input).toBeFocused()
  await expect(input).toHaveAttribute('role', 'combobox')
  for (const name of ['Show shortcuts', 'New page', 'New issue', 'Open settings', 'Show or hide navigation', 'Add an issue to this project']) {
    await expect(commands.filter({ hasText: name })).toHaveCount(1)
  }
  await page.keyboard.press('ControlOrMeta+k')
  await expect(palette).toHaveCount(0)

  // Titles match as you type (the shorter first); text matches follow them.
  await page.keyboard.press('ControlOrMeta+k')
  await input.fill(word)
  await expect(items.nth(0)).toContainText(`${word} guide`)
  await expect(items.nth(1)).toContainText(`${prefix}-1`)
  await expect(items.nth(2)).toContainText('Sweep the deck')
  await expect(page.getByTestId('palette-search')).toContainText(`Search for “${word}”`)
  // The active row follows ↑ ↓ and is the combobox's active descendant.
  await page.keyboard.press('ArrowDown')
  const active = await input.getAttribute('aria-activedescendant')
  await expect(page.locator(`[id="${active}"]`)).toContainText(`${prefix}-1`)
  await expect(page.locator(`[id="${active}"]`)).toHaveAttribute('aria-selected', 'true')

  // An issue key comes first; Enter opens it.
  await input.fill(`${prefix.toLowerCase()}-2`)
  await expect(items.first()).toContainText('Sweep the deck')
  await page.keyboard.press('Enter')
  await expect(palette).toHaveCount(0)
  await expect(page).toHaveURL(new RegExp(`/issue/${prefix}-2$`))

  // `>` lists commands only; running one acts on the screen (the status picker).
  await page.keyboard.press('ControlOrMeta+k')
  await input.fill('>status')
  await expect(items).toHaveCount(0)
  await expect(commands).toHaveCount(1)
  await expect(commands.first()).toContainText('Change status')
  await expect(commands.first().locator('kbd')).toHaveText('S')
  await page.keyboard.press('Enter')
  await expect(page.getByTestId('status-menu')).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(page.getByTestId('status-menu')).toHaveCount(0)

  // Nothing found says so; the commands that match still show.
  await page.keyboard.press('ControlOrMeta+k')
  await input.fill(`${word}zz`)
  await expect(page.getByTestId('palette-empty')).toHaveText('No matches.')
  await page.keyboard.press('Escape')

  // In the editor too, and Esc gives focus back to it.
  await enterEdit(page)
  const editor = page.getByTestId('editor')
  await page.keyboard.press('ControlOrMeta+k')
  await expect(palette).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(palette).toHaveCount(0)
  await expect(editor).toBeFocused()
  await expect(editor).toHaveAttribute('data-mode', 'edit')
  await page.keyboard.press('Escape')

  // A command: hide the navigation, then show it again.
  await page.keyboard.press('ControlOrMeta+k')
  await input.fill('>navigation')
  await page.keyboard.press('Enter')
  await expect(page.getByRole('button', { name: 'Show navigation' })).toBeVisible()
  await page.keyboard.press('ControlOrMeta+k')
  await input.fill('>hide nav')
  await page.keyboard.press('Enter')
  await expect(page.getByRole('button', { name: 'Hide navigation' })).toBeVisible()

  // The shortcut list, grouped by screen.
  await page.keyboard.press('ControlOrMeta+k')
  await input.fill('>shortcuts')
  await page.keyboard.press('Enter')
  const list = page.getByTestId('shortcut-list')
  await expect(list).toBeVisible()
  for (const group of ['Anywhere', 'Navigation', 'Issue list', 'Issue', 'Page and issue']) {
    await expect(list.getByRole('heading', { name: group, exact: true })).toBeVisible()
  }
  await expect(list.getByTestId('shortcut-issue.status')).toContainText('Change status')
  await page.keyboard.press('Escape')
  await expect(list).toHaveCount(0)

  // New issue: the project's quick add takes focus.
  await page.keyboard.press('ControlOrMeta+k')
  await input.fill('>new issue')
  await page.keyboard.press('Enter')
  await expect(page).toHaveURL(new RegExp(`/p/${prefix}$`))
  await expect(page.getByTestId('quick-add')).toBeFocused()

  // New page opens a new page in this workspace.
  await page.getByTestId('quick-add').blur()
  await page.keyboard.press('ControlOrMeta+k')
  await input.fill('>new page')
  await page.keyboard.press('Enter')
  await expect(page).toHaveURL(/\/page\//)
  await expect(page.getByTestId('editor')).toBeVisible()
})
