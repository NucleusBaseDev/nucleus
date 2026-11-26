// Sets the theme before first paint, so a light-theme user never sees a dark
// flash. A same-origin file, not an inline script, so the AD-33 CSP can stay
// `script-src 'self'`. Mirrors src/ui/theme.ts (stored choice, then the
// system, then dark), which takes over once the app loads.
;(function () {
  var choice = null
  try {
    choice = window.localStorage.getItem('nucleus.theme')
  } catch {
    // Blocked storage: follow the system.
  }
  if (choice !== 'light' && choice !== 'dark') {
    choice = window.matchMedia && window.matchMedia('(prefers-color-scheme: light)').matches ? 'light' : 'dark'
  }
  document.documentElement.dataset.theme = choice
})()
