import type { Page } from '@playwright/test'
import { v7 as uuidv7 } from 'uuid'
import { cmd, isolatedOrg } from './kb-helpers.ts'
import { expect, test } from './test.ts'

// A board card's line on the work: who has the issue, that they went quiet, or how far its criteria are.

const criteria = (done: number, total: number) =>
  `- [x] Not one\n\n## Acceptance criteria\n\n${Array.from({ length: total }, (_, k) => `- [${k < done ? 'x' : ' '}] Item ${k + 1}`).join('\n')}\n\n## Outcome\n\n- [ ] Nor this\n`

async function setUp(page: Page) {
  const org = await isolatedOrg(page.request, 'Work')
  const orgId = org.orgId
  const project = await cmd<{ id: string }>(page.request, 'issues.CreateProject', { orgId, projectId: uuidv7(), workspaceId: org.wsId, name: 'Work', keyPrefix: 'WRK' })
  const create = async (title: string, markdown = '') => {
    const issueId = uuidv7()
    await cmd(page.request, 'issues.CreateIssue', { orgId, projectId: project.id, issueId, title, markdown })
    return issueId
  }
  const open = async () => {
    await page.goto(`/o/${orgId}/p/WRK`)
    await page.getByTestId('view-switch').getByRole('radio', { name: 'Board' }).click()
    await expect(page.getByTestId('board')).toBeVisible()
  }
  const card = (title: string) => page.getByTestId('board-card').filter({ hasText: title })
  return { orgId, projectId: project.id, create, open, card, work: (title: string) => card(title).getByTestId('card-work') }
}

test('a card says who has the issue, then that they went quiet, else how many criteria are done', async ({ page }) => {
  const { orgId, create, open, card, work } = await setUp(page)
  const claimed = await create('Paint the shed', criteria(1, 2))
  const counted = await create('Mow the lawn', criteria(3, 5))
  await create('Read a book')
  await cmd(page.request, 'issues.ClaimIssue', { orgId, issueId: claimed })
  await page.clock.install()
  await open()

  await expect(work('Paint the shed')).toHaveText('root, 1 min')
  await expect(work('Mow the lawn')).toHaveText('3 of 5 done')
  await expect(card('Read a book')).toBeVisible()
  await expect(work('Read a book')).toHaveCount(0)
  // Part of what a screen reader reads for the card.
  await expect(card('Paint the shed').getByRole('link')).toHaveAccessibleName(/Paint the shed.*root ?, 1 min/)
  await expect(card('Mow the lawn').getByRole('link')).toHaveAccessibleName(/Mow the lawn.*3 of 5 done/)

  // Someone else ticks one: the card follows.
  await cmd(page.request, 'issues.CheckCriteria', { orgId, issueId: counted, items: [{ n: 4 }], checked: true })
  await expect(work('Mow the lawn')).toHaveText('4 of 5 done')

  // Half a day later, on the same screen.
  await page.evaluate(() => document.documentElement.setAttribute('data-same-page', ''))
  await page.clock.fastForward('12:05:00')
  await expect(work('Paint the shed')).toHaveText('Quiet for 12 h, claimed by root')
  await expect(work('Paint the shed').locator('svg')).toBeVisible()
  await expect(card('Paint the shed').getByRole('link')).toHaveAccessibleName(/Paint the shed.*Quiet for 12 h/)
  await expect(page.locator('html[data-same-page]')).toHaveCount(1)
})

test('a criterion ticked on the issue shows on its card on the way back', async ({ page }) => {
  const { create, open, card, work } = await setUp(page)
  await create('Mow the lawn', criteria(0, 2))
  await open()
  await expect(work('Mow the lawn')).toHaveText('0 of 2 done')
  await card('Mow the lawn').getByRole('link').click()
  await expect(page.getByTestId('editor')).toBeVisible()
  await page.getByTestId('editor').getByRole('checkbox').nth(1).click()
  await expect(page.getByTestId('save-status')).toHaveAttribute('data-state', /saved/)
  await page.goBack()
  await expect(work('Mow the lawn')).toHaveText('1 of 2 done')
})

test('many criteria stay inside the card, also in a wide font', async ({ page }) => {
  const { create, open, card, work } = await setUp(page)
  await create('Mow the lawn', criteria(123, 140))
  await open()
  await expect(work('Mow the lawn')).toHaveText('123 of 140 done')
  await page.evaluate(() => document.documentElement.style.setProperty('--font-ui', 'Verdana, "DejaVu Sans", sans-serif'))
  const [outer, inner] = [(await card('Mow the lawn').boundingBox())!, (await work('Mow the lawn').getByText('123 of 140 done').last().boundingBox())!]
  expect(inner.x).toBeGreaterThan(outer.x)
  expect(inner.x + inner.width).toBeLessThan(outer.x + outer.width)
})

test('the header counts what was done this week, also when someone else changes it', async ({ page }) => {
  const { orgId, projectId, create, open } = await setUp(page)
  const shed = await create('Paint the shed')
  const lawn = await create('Mow the lawn')
  await open()
  const summary = page.getByTestId('project-open-count')
  await expect(summary).toHaveText('2 open')
  const { statuses } = (await (await page.request.get(`/api/v1/o/${orgId}/projects/${projectId}/issues`)).json()) as { statuses: { id: string; name: string }[] }
  const move = (issueId: string, name: string) => cmd(page.request, 'issues.SetStatus', { orgId, issueId, statusId: statuses.find((s) => s.name === name)!.id })
  await move(shed, 'Done')
  await expect(summary).toHaveText('1 open, 1 done this week')
  await move(lawn, 'Done')
  await expect(summary).toHaveText('0 open, 2 done this week')
  await move(lawn, 'Todo')
  await expect(summary).toHaveText('1 open, 1 done this week')
  for (const width of [1100, 900, 700]) {
    await page.setViewportSize({ width, height: 800 })
    const controls = page.getByTestId('view-switch')
    await expect(controls).toBeInViewport({ ratio: 1 })
    // Shortened or gone before it reaches the controls.
    const text = (await summary.isVisible()) ? await summary.boundingBox() : null
    const box = (await controls.boundingBox())!
    if (text && Math.abs(text.y - box.y) < box.height) expect(text.x + text.width).toBeLessThanOrEqual(box.x)
  }
  await cmd(page.request, 'history.TrashItem', { orgId, itemKind: 'issue', itemId: shed })
  await expect(summary).toHaveText('1 open')
})
