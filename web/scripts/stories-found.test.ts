// @vitest-environment node
import { globSync } from 'node:fs'
import { expect, it } from 'vitest'
import main from '../.storybook/main.ts'

// The browser runs of the stories pass when they find none: the unit tests
// beside them still ran. This fails when Storybook's pattern stops matching.
it('finds the stories', () => {
  const found = main.stories.flatMap((pattern) => globSync(pattern, { cwd: '.storybook' })).map((file) => file.replaceAll('\\', '/'))
  expect(found).toContain('../src/ui/Confirm.stories.tsx')
})
