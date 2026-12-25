import { activate, expect, test, type Page } from './test.ts'
import { createFolder, createPage, isolatedOrg, openRail, readTree, row, uniq, type Org } from './kb-helpers.ts'

// Story 11 acceptance for the web: a folder's purpose and the AI and Non-AI
// tags, set from the tree's item menu. Runs on desktop and phone-touch.

async function openMenu(page: Page, name: string) {
  await activate(row(page, name).getByRole('button', { name: `More actions for ${name}` }))
  await expect(page.getByRole('menu')).toBeVisible()
}

async function choose(page: Page, name: string, item: string) {
  await openMenu(page, name)
  await activate(page.getByRole('menuitem', { name: item }))
  await expect(page.getByRole('menu')).toHaveCount(0)
}

type Tagged = { id: string; tag: string; purpose?: string }

async function stored(page: Page, org: Org, id: string): Promise<Tagged | undefined> {
  const tree = (await readTree(page.request, org)) as unknown as { folders: Tagged[]; pages: Tagged[] }
  return [...tree.folders, ...tree.pages].find((x) => x.id === id)
}

const badge = (page: Page, name: string) => row(page, name).getByTestId('tag-badge')

async function setup(page: Page) {
  const org = await isolatedOrg(page.request, 'Tags')
  const folder = uniq('Tagged')
  const child = uniq('Child')
  const folderId = await createFolder(page.request, org, folder)
  const childId = await createPage(page.request, org, { folderId, name: child })
  await page.goto(`/o/${org.orgId}/page/${childId}`)
  await expect(page.getByTestId('editor')).toBeVisible()
  await openRail(page)
  await expect(row(page, child)).toBeVisible()
  return { org, folder, folderId, child, childId }
}

test.describe('tags and folder purpose', () => {
  test('a folder is marked Non-AI, its page inherits the lock, and the tag is removed', async ({ page }) => {
    const { org, folder, folderId, child, childId } = await setup(page)
    await expect(badge(page, folder)).toHaveCount(0)

    await choose(page, folder, 'Mark Non-AI')
    await expect(badge(page, folder)).toHaveAttribute('data-tag', 'non_ai')
    await expect(badge(page, folder)).not.toHaveAttribute('data-inherited', 'true')
    await expect(row(page, folder)).toHaveAccessibleDescription('Non-AI')
    await expect(badge(page, child)).toHaveAttribute('data-tag', 'non_ai')
    await expect(badge(page, child)).toHaveAttribute('data-inherited', 'true')
    await expect(row(page, child)).toHaveAccessibleDescription('Non-AI (from a folder above)')
    await expect(page.getByTestId('announcer')).toHaveText(`Marked ${folder} as Non-AI`)
    await expect(row(page, folder)).toBeFocused()
    await expect.poll(async () => (await stored(page, org, folderId))?.tag).toBe('non_ai')
    expect((await stored(page, org, childId))?.tag).toBe('')

    // A tagged item can only lose its tag.
    await openMenu(page, folder)
    await expect(page.getByRole('menuitem', { name: 'Remove tag' })).toBeVisible()
    await expect(page.getByRole('menuitem', { name: /^Mark/ })).toHaveCount(0)
    await page.keyboard.press('Escape')

    await page.reload()
    await openRail(page)
    await expect(badge(page, folder)).toHaveAttribute('data-tag', 'non_ai')

    await choose(page, folder, 'Remove tag')
    await expect(badge(page, folder)).toHaveCount(0)
    await expect(badge(page, child)).toHaveCount(0)
    await expect.poll(async () => (await stored(page, org, folderId))?.tag).toBe('')
  })

  test('a page is marked AI', async ({ page }) => {
    const { org, folder, child, childId } = await setup(page)
    await openMenu(page, child)
    await expect(page.getByRole('menuitem', { name: 'Set purpose…' })).toHaveCount(0)
    await expect(page.getByRole('menuitem', { name: 'Remove tag' })).toHaveCount(0)
    await activate(page.getByRole('menuitem', { name: 'Mark AI', exact: true }))
    // The modal menu hides the tree from assistive technology until it closes.
    await expect(page.getByRole('menu')).toHaveCount(0)

    await expect(badge(page, child)).toHaveAttribute('data-tag', 'ai')
    await expect(badge(page, child)).toHaveText('AI-tagged')
    await expect(row(page, child)).toHaveAccessibleDescription('AI-tagged')
    await expect(badge(page, folder)).toHaveCount(0)
    await expect.poll(async () => (await stored(page, org, childId))?.tag).toBe('ai')
    await choose(page, child, 'Remove tag')
    await expect(badge(page, child)).toHaveCount(0)
    await expect.poll(async () => (await stored(page, org, childId))?.tag).toBe('')
  })

  test('a folder’s purpose is set, kept and cleared', async ({ page }) => {
    const { org, folder, folderId } = await setup(page)

    await choose(page, folder, 'Set purpose…')
    const dialog = page.getByRole('dialog', { name: `Purpose of “${folder}”` })
    await expect(dialog).toBeVisible()
    const input = dialog.getByRole('textbox', { name: 'Purpose' })
    await expect(input).toBeFocused()
    await expect(input).toHaveValue('')
    await input.fill('x'.repeat(501))
    await activate(dialog.getByRole('button', { name: 'Save' }))
    await expect(dialog.getByText('Purpose can be up to 500 characters.')).toBeVisible()
    await input.fill('  ADRs  ')
    await input.press('Enter')
    await expect(dialog).toHaveCount(0)
    await expect(row(page, folder)).toBeFocused()
    await expect.poll(async () => (await stored(page, org, folderId))?.purpose).toBe('ADRs')

    await page.reload()
    await openRail(page)
    await choose(page, folder, 'Set purpose…')
    await expect(input).toHaveValue('ADRs')
    // Cancel keeps it.
    await input.fill('Other')
    await activate(dialog.getByRole('button', { name: 'Cancel' }))
    await expect(dialog).toHaveCount(0)
    await choose(page, folder, 'Set purpose…')
    await expect(input).toHaveValue('ADRs')
    await input.fill('')
    await activate(dialog.getByRole('button', { name: 'Save' }))
    await expect.poll(async () => (await stored(page, org, folderId))?.purpose).toBe('')
  })
})
