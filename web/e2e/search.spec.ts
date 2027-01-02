import { v7 as uuidv7 } from 'uuid'
import { activate, expect, test } from './test.ts'
import { cmd, firstOrg, isPhone, openRail, uniq } from './kb-helpers.ts'

// FEN-78 (BEN-51; FR-52, FR-53, NFR-4): search the organization from the
// rail: results as you type with the match marked, an issue key, the
// filters, the keyboard, and opening a result. Desktop and phone-touch.

test('search finds pages and issues as you type, filters them and opens one', { tag: '@key-flow' }, async ({ page }) => {
  const org = await firstOrg(page.request)
  // A word no other spec writes, so only these items match.
  const word = uniq('zorbex').toLowerCase().replace(/[^a-z0-9]/g, '')
  const prefix = ('S' + Math.random().toString(36).slice(2, 6)).toUpperCase().replace(/[^A-Z0-9]/g, 'X')
  const projectId = uuidv7()
  const project = await cmd<{ statuses: { id: string; name: string }[] }>(page.request, 'issues.CreateProject', { orgId: org.orgId, projectId, workspaceId: org.wsId, name: `Find ${prefix}`, keyPrefix: prefix })
  const review = project.statuses.find((s) => s.name === 'Review')!
  await cmd(page.request, 'issues.SetStatusWaits', { orgId: org.orgId, projectId, statusId: review.id, waitsForPerson: true })
  await cmd(page.request, 'issues.CreateIssue', { orgId: org.orgId, issueId: uuidv7(), projectId, title: `Tune the ${word} engine` })
  await cmd(page.request, 'issues.CreateIssue', {
    orgId: org.orgId, issueId: uuidv7(), projectId, title: 'Paint the hangar', status: 'Review', markdown: `Store the ${word} parts in the corner.`,
  })
  await cmd(page.request, 'kb.CreatePage', { orgId: org.orgId, pageId: uuidv7(), folderId: org.homeId, name: `${word} handbook` })

  await page.goto(`/o/${org.orgId}`)
  const nav = await openRail(page)
  await activate(nav.getByTestId('nav-search'))
  const input = page.getByTestId('search-input')
  await expect(input).toBeFocused()
  await expect(page.getByTestId('search-empty')).toBeVisible()

  // As you type: a prefix of the word finds all three; the two title
  // matches (the shorter title first) rank above the text match.
  await input.fill(word.slice(0, -2))
  const results = page.getByTestId('search-result')
  await expect(results).toHaveCount(3)
  await expect(results.nth(0)).toContainText(`${word} handbook`)
  await expect(results.nth(1)).toContainText(`${prefix}-1`)
  await expect(results.nth(1)).toContainText(`Tune the ${word} engine`)
  const text = results.nth(2)
  await expect(text).toContainText('Paint the hangar')
  await expect(text.locator('mark')).toHaveText(word)
  await expect(text).toContainText(`Find ${prefix}`)
  // FEN-310: an issue shows its real status, also one that waits for a person in a project not opened here.
  const line = (title: string) => page.getByTestId('search-results').getByTestId('row-line').filter({ hasText: title })
  await expect(line('Paint the hangar').getByTestId('status-icon')).toHaveAttribute('data-shape', 'waits')
  await expect(line('Tune the').getByTestId('status-icon')).toHaveAttribute('data-category', 'unstarted')
  await expect(page).toHaveURL(/\/search\?q=/)

  // A phone has them in a sheet.
  const openFilters = async () => { if (isPhone(page)) await activate(page.getByTestId('search-filter-button')) }
  const closeFilters = async () => {
    if (!isPhone(page)) return
    await page.keyboard.press('Escape')
    await expect(page.getByTestId('search-filter-sheet')).toHaveCount(0)
  }

  // Pages only, then back to both.
  await openFilters()
  await activate(page.getByTestId('search-filter-kind'))
  await activate(page.getByRole('menuitemradio', { name: 'Pages', exact: true }))
  await closeFilters()
  await expect(results).toHaveCount(1)
  await expect(results.first()).toContainText(`${word} handbook`)
  await openFilters()
  await activate(page.getByTestId('search-clear'))
  await closeFilters()
  await expect(results).toHaveCount(3)

  // The project filter keeps its two issues.
  await openFilters()
  await activate(page.getByTestId('search-filter-project'))
  const projectMenu = page.getByTestId('search-filter-project-menu')
  await projectMenu.getByRole('combobox').fill(`Find ${prefix}`)
  await activate(projectMenu.getByRole('option', { name: `Find ${prefix}` }))
  await page.keyboard.press('Escape')
  await closeFilters()
  await expect(results).toHaveCount(2)
  await openFilters()
  await activate(page.getByTestId('search-clear'))
  await closeFilters()

  // An issue key finds its issue.
  await input.fill(`${prefix.toLowerCase()}-2`)
  await expect(results.first()).toContainText('Paint the hangar')

  // Nothing found says so.
  await input.fill(`${word}qq`)
  await expect(page.getByTestId('search-none')).toHaveText('No matches.')

  // Keyboard: ↓ into the results, ↑ back to the field, ↓↓ to the issue, Enter opens it.
  await input.fill(word)
  await expect(results).toHaveCount(3)
  await input.focus()
  await page.keyboard.press('ArrowDown')
  await expect(results.nth(0)).toBeFocused()
  await page.keyboard.press('ArrowUp')
  await expect(input).toBeFocused()
  await page.keyboard.press('ArrowDown')
  await page.keyboard.press('ArrowDown')
  await expect(results.nth(1)).toBeFocused()
  if (isPhone(page)) await activate(results.nth(1))
  else await page.keyboard.press('Enter')
  await expect(page).toHaveURL(new RegExp(`/o/${org.orgId}/issue/${prefix}-1$`, 'i'))
})

test('a result follows a status set elsewhere, and its status icon opens it too', async ({ page }) => {
  const org = await firstOrg(page.request)
  const word = uniq('quarfex').toLowerCase().replace(/[^a-z0-9]/g, '')
  const keyPrefix = ('Q' + Math.random().toString(36).slice(2, 6)).toUpperCase().replace(/[^A-Z0-9]/g, 'X')
  const [projectId, issueId] = [uuidv7(), uuidv7()]
  await cmd(page.request, 'issues.CreateProject', { orgId: org.orgId, projectId, workspaceId: org.wsId, name: `Find ${keyPrefix}`, keyPrefix })
  await cmd(page.request, 'issues.CreateIssue', { orgId: org.orgId, issueId, projectId, title: `Tune the ${word} engine` })
  await page.goto(`/o/${org.orgId}/search?q=${word}`)
  const icon = page.getByTestId('search-results').getByTestId('status-icon')
  await expect(icon).toHaveAttribute('data-category', 'unstarted')
  await cmd(page.request, 'issues.SetStatus', { orgId: org.orgId, issueId, status: 'In progress' })
  await expect(icon).toHaveAttribute('data-category', 'started')
  const at = (await icon.boundingBox())!
  await page.mouse.click(at.x + at.width / 2, at.y + at.height / 2)
  await expect(page).toHaveURL(new RegExp(`/issue/${keyPrefix}-1`))
})
