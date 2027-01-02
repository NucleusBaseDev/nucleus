import { v7 as uuidv7 } from 'uuid'
import { cmd, isolatedOrg } from './kb-helpers.ts'
import { expect, test } from './test.ts'

// The rows of a list in Settings are put in order by their handles. Move up and
// Move down in a row's menu are in catalog.spec.ts.

test('statuses are put in order with the handle: by pointer, by touch and by keyboard', async ({ page }) => {
  const org = await isolatedOrg(page.request, 'Order')
  const project = await cmd<{ id: string }>(page.request, 'issues.CreateProject', { orgId: org.orgId, projectId: uuidv7(), workspaceId: org.wsId, name: 'Order', keyPrefix: 'ORD' })
  await cmd(page.request, 'issues.CreateStatus', { orgId: org.orgId, projectId: project.id, statusId: uuidv7(), name: 'To check', category: 'started' })
  await page.goto(`/settings/statuses?org=${org.orgId}&level=project&id=${project.id}`)
  const fields = page.getByTestId('catalog-status').getByRole('textbox')
  const order = () => fields.evaluateAll((all) => all.map((el) => (el as HTMLInputElement).value))
  const handle = (name: string) => page.getByRole('button', { name: `Move ${name}`, exact: true })
  const stored = async () => {
    const { statuses } = await (await page.request.get(`/api/v1/o/${org.orgId}/projects/${project.id}/issues`)).json()
    return (statuses as { name: string }[]).map((s) => s.name)
  }
  await expect.poll(order).toEqual(['Backlog', 'Todo', 'In progress', 'Review', 'To check', 'Done'])

  // Drawn with the pointer that the device has, far past the end of its kind: it stays inside.
  const from = (await handle('In progress').boundingBox())!
  const to = (await handle('Done').boundingBox())!
  const x = from.x + from.width / 2
  const [y, end] = [from.y + from.height / 2, to.y + to.height]
  const line = page.getByTestId('row-drop-line')
  if (test.info().project.use.hasTouch) {
    const touch = await page.context().newCDPSession(page)
    const send = (type: 'touchStart' | 'touchMove' | 'touchEnd', at?: number) => touch.send('Input.dispatchTouchEvent', { type, touchPoints: at === undefined ? [] : [{ x, y: at }] })
    await send('touchStart', y)
    await send('touchMove', y + 20)
    await send('touchMove', end)
    await expect(line).toBeVisible()
    await send('touchEnd')
  } else {
    await page.mouse.move(x, y)
    await page.mouse.down()
    await page.mouse.move(x, y + 20)
    await page.mouse.move(x, end)
    await expect(line).toBeVisible()
    await page.mouse.up()
  }
  const dragged = ['Backlog', 'Todo', 'Review', 'To check', 'In progress', 'Done']
  await expect.poll(order).toEqual(dragged)
  await expect(page.getByTestId('announcer')).toHaveText('In progress moved to position 5 of 6')
  await expect.poll(stored).toEqual(dragged)

  // The keys move it, and the focus goes with it.
  await handle('Review').focus()
  await page.keyboard.press('ArrowDown')
  await page.keyboard.press('ArrowDown')
  await expect(page.getByTestId('announcer')).toHaveText('Review moved to position 5 of 6')
  await expect(handle('Review')).toBeFocused()
  const moved = ['Backlog', 'Todo', 'To check', 'In progress', 'Review', 'Done']
  await expect.poll(order).toEqual(moved)
  await expect.poll(stored).toEqual(moved)
  await page.reload()
  await expect.poll(order).toEqual(moved)
})
