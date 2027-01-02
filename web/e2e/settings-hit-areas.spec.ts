import type { Page } from '@playwright/test'
import { v7 as uuidv7 } from 'uuid'
import { cmd, isolatedOrg, uniq } from './kb-helpers.ts'
import { activate, expect, test } from './test.ts'

// A button's hit area may be larger than what is drawn. In the rows of Settings
// none may reach over the next one: a press beside Edit must not delete.

/** What reaches over what in the content of the open screen, as "a over b by 8 x 44". */
const overlaps = (page: Page) => page.locator('#content').evaluate((content) => {
  type Box = { left: number; top: number; right: number; bottom: number }
  const px = (v: string) => Number.parseFloat(v) || 0
  /** The element with what its ::before and ::after add to it. */
  const reach = (el: Element): Box => {
    const box = el.getBoundingClientRect()
    const out = { left: box.left, top: box.top, right: box.right, bottom: box.bottom }
    const own = getComputedStyle(el)
    if (own.position === 'static') return out
    for (const part of ['::before', '::after']) {
      const s = getComputedStyle(el, part)
      if (s.content === 'none' || s.position !== 'absolute' || s.pointerEvents === 'none') continue
      const left = box.left + px(own.borderLeftWidth) + px(s.left)
      const top = box.top + px(own.borderTopWidth) + px(s.top)
      out.left = Math.min(out.left, left)
      out.top = Math.min(out.top, top)
      out.right = Math.max(out.right, left + px(s.width))
      out.bottom = Math.max(out.bottom, top + px(s.height))
    }
    return out
  }
  const controls = [...content.querySelectorAll('button, input, select, textarea, a[href]')]
    .filter((el) => el.checkVisibility() && el.getBoundingClientRect().width > 1)
    .map((el) => ({ el, name: el.getAttribute('aria-label') ?? el.textContent?.trim() ?? el.tagName, box: reach(el) }))
  const found: string[] = []
  controls.forEach((a, i) => controls.slice(i + 1).forEach((b) => {
    if (a.el.contains(b.el) || b.el.contains(a.el)) return
    const x = Math.min(a.box.right, b.box.right) - Math.max(a.box.left, b.box.left)
    const y = Math.min(a.box.bottom, b.box.bottom) - Math.max(a.box.top, b.box.top)
    if (x > 0.5 && y > 0.5) found.push(`${a.name} over ${b.name} by ${Math.round(x)} x ${Math.round(y)}`)
  }))
  return { controls: controls.length, found }
})

test('no hit area in the lists of Settings reaches over another', async ({ page }) => {
  test.slow()
  const org = await isolatedOrg(page.request, 'Hit areas')
  const inOrg = { orgId: org.orgId }
  const make = (name: string) => cmd<{ id: string }>(page.request, 'issues.CreateProject', { ...inOrg, projectId: uuidv7(), workspaceId: org.wsId, name, keyPrefix: name.toUpperCase() })
  const project = await make('Hits')
  for (const name of ['Design', 'Backend']) await cmd(page.request, 'issues.CreateLabel', { ...inOrg, projectId: project.id, labelId: uuidv7(), name, color: 'sky' })
  for (const name of ['Olda', 'Oldb']) await cmd(page.request, 'history.TrashItem', { ...inOrg, itemKind: 'project', itemId: (await make(name)).id })
  for (const name of ['One', 'Two']) {
    const folderId = uuidv7()
    await cmd(page.request, 'kb.CreateFolder', { ...inOrg, folderId, parentId: org.homeId, name })
    await cmd(page.request, 'history.TrashItem', { ...inOrg, itemKind: 'folder', itemId: folderId })
  }
  for (const [name, type] of [['Team', 'select'], ['Points', 'number']]) {
    await cmd(page.request, 'issues.DefineAttribute', { ...inOrg, workspaceId: org.wsId, attributeId: uuidv7(), name, type, ...(type === 'select' && { options: ['Core', 'Web'] }) })
  }
  for (const key of ['status_template', 'type_template']) {
    const value = key === 'type_template' ? [{ name: 'Task' }, { name: 'Bug' }] : [{ name: 'Todo', category: 'unstarted' }, { name: 'Done', category: 'done' }]
    await cmd(page.request, 'settings.Set', { ...inOrg, level: 'workspace', scopeId: org.wsId, key, value })
  }
  for (let i = 0; i < 2; i++) {
    const userId = uuidv7()
    await cmd(page.request, 'org.CreateUser', { userId, username: uniq('hit').replace(' ', '-'), password: 'hit area password' })
    await cmd(page.request, 'org.GrantRole', { ...inOrg, userId, resourceKind: 'org', resourceId: org.orgId, role: 'editor' })
    await cmd(page.request, 'org.CreateAccessToken', { tokenId: uuidv7(), name: uniq('Hit') })
  }

  const at = (level: string, id?: string) => `?org=${org.orgId}&level=${level}${id ? `&id=${id}` : ''}`
  const workspace = at('workspace', org.wsId)
  const check = async (what: string) => {
    const { controls, found } = await overlaps(page)
    expect(controls, what).toBeGreaterThan(1)
    expect(found, what).toEqual([])
  }
  const screens: [path: string, row: string][] = [
    [`statuses${at('project', project.id)}`, 'catalog-row'],
    [`statuses${workspace}`, 'template-row'],
    [`general${workspace}`, 'setting-row'],
    [`trash${workspace}`, 'trash-row'],
    [`members${at('org', org.orgId)}`, 'member-row'],
    [`users${workspace}`, 'user-row'],
    [`tokens${workspace}`, 'token-row'],
  ]
  for (const [path, row] of screens) {
    await page.goto(`/settings/${path}`)
    await expect(page.getByTestId(row).nth(1)).toBeVisible()
    await check(path)
  }

  // With the fields of a new status and a new label open, too.
  await page.goto(`/settings/${screens[0][0]}`)
  await activate(page.getByRole('button', { name: 'New status' }))
  await activate(page.getByRole('button', { name: 'New label' }))
  await expect(page.getByLabel('New label name')).toBeFocused()
  await check('new entries')
})
