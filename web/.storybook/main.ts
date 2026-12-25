import type { StorybookConfig } from '@storybook/react-vite'
import type { Channel } from 'storybook/internal/channels'
import { REQUEST_WHATS_NEW_DATA, RESULT_WHATS_NEW_DATA } from 'storybook/internal/core-events'

export default {
  framework: '@storybook/react-vite',
  stories: ['../src/**/*.stories.tsx'],
  addons: ['@storybook/addon-docs', '@storybook/addon-a11y', '@storybook/addon-vitest'],
  // web/public is served at the root already. Here its images also stand in
  // for uploaded logos, which the app loads by id from this path.
  staticDirs: [{ from: '../public', to: '/api/v1/theme-assets' }],
  core: { disableTelemetry: true, disableWhatsNewNotifications: true, disableProjectJson: true },
  // Turning off the news notifications still fetches the news from storybook.js.org.
  experimental_serverChannel: (channel: Channel) => {
    channel.removeAllListeners(REQUEST_WHATS_NEW_DATA)
    channel.on(REQUEST_WHATS_NEW_DATA, () => channel.emit(RESULT_WHATS_NEW_DATA, { data: { status: 'ERROR' } }))
    return channel
  },
  features: {
    // The Theme switch in preview.tsx sets the background with the theme.
    backgrounds: false,
    componentsManifest: false,
    menuOnboardingChecklist: false,
    sidebarOnboardingChecklist: false,
  },
  viteFinal: (config) => ({
    ...config,
    // The app's shell plugin wants index.html and writes the service worker.
    plugins: config.plugins?.filter((p) => !(p && 'name' in p && p.name === 'nucleus-shell')),
    // A story never reaches a real server (server.ts answers it).
    server: { ...config.server, proxy: undefined },
  }),
} satisfies StorybookConfig & { experimental_serverChannel: (channel: Channel) => Channel }
