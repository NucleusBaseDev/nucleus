import type { StorybookConfig } from '@storybook/react-vite'

export default {
  framework: '@storybook/react-vite',
  stories: ['../src/**/*.stories.tsx'],
  // web/public is served at the root already. Here its images also stand in
  // for uploaded logos, which the app loads by id from this path.
  staticDirs: [{ from: '../public', to: '/api/v1/theme-assets' }],
  core: { disableTelemetry: true, disableWhatsNewNotifications: true, disableProjectJson: true },
  features: {
    // The Theme switch in preview.tsx sets the background with the theme.
    backgrounds: false,
    componentsManifest: false,
    menuOnboardingChecklist: false,
    sidebarOnboardingChecklist: false,
  },
  // Reading prop types needs an add-on or TypeScript 7.1. The controls follow each story's args.
  typescript: { reactDocgen: false },
  viteFinal: (config) => ({
    ...config,
    // The app's shell plugin wants index.html and writes the service worker.
    plugins: config.plugins?.filter((p) => !(p && 'name' in p && p.name === 'nucleus-shell')),
    // A story never reaches a real server (server.ts answers it).
    server: { ...config.server, proxy: undefined },
  }),
} satisfies StorybookConfig
