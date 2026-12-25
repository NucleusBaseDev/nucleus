import type { Preview } from '@storybook/react-vite'
import { useLayoutEffect } from 'react'
import '../src/sheets'
// The theme fonts a workspace may choose, as the app loads them.
import '../src/ui/ThemeBinding'
import { setThemeChoice } from '../src/ui/theme'
import { A11Y_EXCEPTIONS } from './a11yExceptions'
import { themeOf } from './decorators'
import './preview.css'
import { installServer, serve } from './server'

export default {
  tags: ['autodocs'],
  parameters: {
    layout: 'padded',
    // A problem fails the story's test, and shows in the Accessibility panel.
    a11y: { test: 'error', config: { rules: A11Y_EXCEPTIONS.map(({ id, selector }) => ({ id, selector })) } },
  },
  initialGlobals: { theme: 'dark' },
  globalTypes: {
    theme: {
      description: 'Theme',
      toolbar: {
        icon: 'mirror',
        items: [
          { value: 'dark', title: 'Dark' },
          { value: 'light', title: 'Light' },
        ],
        dynamicTitle: true,
      },
    },
  },
  beforeAll: () => installServer(),
  // A story that sets no server state must not get the previous story's.
  beforeEach: () => serve(),
  // Runs before the accessibility check: the pretend server's answers are drawn by then.
  afterEach: () => new Promise<void>((done) => requestAnimationFrame(() => requestAnimationFrame(() => done()))),
  decorators: [
    function Themed(Story, context) {
      const theme = themeOf(context)
      useLayoutEffect(() => setThemeChoice(theme), [theme])
      return <Story />
    },
  ],
} satisfies Preview
