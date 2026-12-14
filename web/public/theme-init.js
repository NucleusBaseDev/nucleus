// Only the login screen remembers a browser choice. Account screens start on System.
;(function () {
  var choice = null
  try {
    if (window.location.pathname === '/login') choice = window.localStorage.getItem('nucleus.login-theme')
  } catch {
    // Blocked storage: follow the system.
  }
  if (choice !== 'light' && choice !== 'dark') {
    choice = window.matchMedia && window.matchMedia('(prefers-color-scheme: light)').matches ? 'light' : 'dark'
  }
  document.documentElement.dataset.theme = choice
})()
