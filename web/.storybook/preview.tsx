import type { Preview } from '@storybook/react-vite'
import { useLayoutEffect } from 'react'
import '../src/sheets'
import '../src/sheetsLast'
// The theme fonts a workspace may choose, as the app loads them.
import '../src/ui/ThemeBinding'
import { setThemeChoice } from '../src/ui/theme'
import { themeOf } from './decorators'
import './preview.css'
import { installServer, serve } from './server'

export default {
  parameters: { layout: 'padded' },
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
  decorators: [
    function Themed(Story, context) {
      const theme = themeOf(context)
      useLayoutEffect(() => setThemeChoice(theme), [theme])
      return <Story />
    },
  ],
} satisfies Preview
