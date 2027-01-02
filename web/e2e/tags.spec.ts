import { v7 as uuidv7 } from 'uuid'
import { activate, expect, test, type Page } from './test.ts'
import { cmd, createFolder, createPage, expandFolders, isolatedOrg, isPhone, openRail, readTree, row, uniq, type Org } from './kb-helpers.ts'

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

/** An agent writes the page: a tool call with a token of its own, from the client "Test Agent". */
async function agentWrites(page: Page, org: Org, pageId: string, markdown: string) {
  const { token } = await cmd<{ token: string }>(page.request, 'org.CreateAccessToken', { tokenId: uuidv7(), name: uniq('Agent') })
  const { contentRevision } = (await (await page.request.get(`/api/v1/o/${org.orgId}/pages/${pageId}`)).json()) as { contentRevision: number }
  const res = await page.request.post('/mcp', {
    headers: {
      Authorization: `Bearer ${token}`, Accept: 'application/json, text/event-stream',
      'MCP-Protocol-Version': '2026-07-28', 'Mcp-Method': 'tools/call', 'Mcp-Name': 'kb_update_page',
    },
    data: {
      jsonrpc: '2.0', id: 1, method: 'tools/call',
      params: {
        name: 'kb_update_page', arguments: { orgId: org.orgId, pageId, markdown, baseContentRevision: contentRevision },
        _meta: {
          'io.modelcontextprotocol/protocolVersion': '2026-07-28',
          'io.modelcontextprotocol/clientCapabilities': {},
          'io.modelcontextprotocol/clientInfo': { name: 'Test Agent', version: '1' },
        },
      },
    },
  })
  expect(await res.text()).not.toContain('"isError":true')
}

async function setup(page: Page) {
  const org = await isolatedOrg(page.request, 'Tags')
  const folder = uniq('Tagged')
  const child = uniq('Child')
  const folderId = await createFolder(page.request, org, folder)
  const childId = await createPage(page.request, org, { folderId, name: child })
  await page.goto(`/o/${org.orgId}/page/${childId}`)
  await expect(page.getByTestId('editor')).toBeVisible()
  await openRail(page)
  await expandFolders(page, folder)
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

  // FEN-276.
  test('the AI banner says who tagged the page and when an agent last wrote it, as it happens', async ({ page }) => {
    const { org, folder, childId } = await setup(page)
    const phone = isPhone(page)
    await choose(page, folder, 'Mark AI')
    // A phone's menu opens from Today: back to the page.
    if (phone) await page.goto(`/o/${org.orgId}/page/${childId}`)
    const banner = page.getByTestId('ai-banner')
    const facts = banner.getByTestId('ai-facts')
    await expect(banner).toContainText('Only AI is expected to change this page.')
    if (!phone) await expect(facts).toHaveText('Tagged by root')
    const height = (await banner.boundingBox())!.height

    await agentWrites(page, org, childId, Array.from({ length: 80 }, (_, i) => `Line ${i}`).join('\n\n'))
    // The open text waits for the reader's Reload; the banner doesn't.
    await expect(page.getByTestId('stale-notice')).toBeVisible()
    if (!phone) {
      await expect(facts).toHaveText(/^Tagged by root · last AI edit (just now|\d+ (sec|min))/i)
      const [b, f] = [(await banner.boundingBox())!, (await facts.boundingBox())!]
      expect(Math.round(b.x + b.width - f.x - f.width)).toBe(24)
      expect(b.height).toBe(height)
      await facts.locator('time').hover()
      await expect(page.getByTestId('date-tip')).toBeVisible()
      // Where there is no room for both, the sentence stays whole.
      await page.setViewportSize({ width: 680, height: 700 })
      await expect(facts).toBeHidden()
      expect((await banner.boundingBox())!.height).toBe(height)
    } else await expect(facts).toHaveCount(0)
    // It is said once: nothing announces the new facts.
    await expect(page.getByTestId('announcer')).not.toContainText(/Tagged by|AI edit/)

    await activate(page.getByTestId('stale-notice').getByRole('button', { name: 'Reload' }))
    await expect(page.getByTestId('editor')).toContainText('Line 79')
    await page.locator('#content').evaluate((el) => (el.scrollTop = 400))
    await activate(page.getByTestId('ai-mark'))
    const note = page.getByRole('dialog', { name: 'AI tag' })
    await expect(note.getByTestId('ai-facts')).toHaveText(/^Tagged by root · last AI edit /)
    await expect(note).toBeInViewport({ ratio: 1 })
  })

  // FEN-276.
  test('a long name is cut in the AI banner before the sentence or the time', async ({ page }) => {
    test.skip(isPhone(page), 'the phone shows the facts only in the note of the mark')
    const { org, childId } = await setup(page)
    await cmd(page.request, 'kb.SetUserAITag', { orgId: org.orgId, itemKind: 'page', itemId: childId })
    await page.route(`**/pages/${childId}`, async (route) => {
      const res = await route.fetch()
      await route.fulfill({ response: res, json: { ...(await res.json()), ai: { taggedBy: `${'long-name-'.repeat(20)}(Claude Code)`, lastEditAt: new Date().toISOString() } } })
    })
    await page.setViewportSize({ width: 1100, height: 700 })
    await page.reload()
    const banner = page.getByTestId('ai-banner')
    await expect(banner.locator('time')).toBeInViewport({ ratio: 1 })
    expect((await banner.boundingBox())!.height).toBe(34)
    const cut = (text: RegExp) => banner.getByText(text).evaluate((el) => el.scrollWidth > el.clientWidth)
    expect(await cut(/^Tagged by/)).toBe(true)
    expect(await cut(/^Only AI/)).toBe(false)
    // The page may be reading itself again by now: that answer is not waited for.
    await page.unrouteAll({ behavior: 'ignoreErrors' })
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
