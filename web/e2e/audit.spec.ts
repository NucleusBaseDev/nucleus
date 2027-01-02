import { v7 as uuidv7 } from 'uuid'
import { ROOT_PASSWORD, expect, signInForm, test } from './fresh-server.ts'
import { cmd, enterSettings } from './kb-helpers.ts'

test('root opens the instance audit log from Settings', async ({ page, freshRoot }) => {
  const base = freshRoot.baseURL
  await page.goto(base + '/login')
  await signInForm(page, ROOT_PASSWORD)
  await expect(page.getByRole('heading', { name: 'No organization yet' })).toBeVisible({ timeout: 10_000 })
  const orgId = uuidv7()
  await cmd(page.request, 'org.CreateOrg', { orgId, name: 'Audit example' }, base)
  await page.goto(base + '/o/' + orgId)
  await enterSettings(page, 'Audit log')
  const events = page.getByRole('list', { name: 'Audit events' })
  await expect(events.getByText('Sign-in', { exact: true })).toBeVisible()
  await expect(events.getByRole('listitem').filter({ hasText: 'Organization created' })).toContainText('Audit example')
  await expect(events).not.toContainText(ROOT_PASSWORD)
})
