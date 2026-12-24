// The cascade of the global style sheets, in one place: which module imports
// which must not decide which of two equal rules wins. shared.css is first, so
// a feature's own rule wins over it; tokens, shell and controls stay last.
import './ui/shared.css'
import './ui/logo.css'
import './ui/loader.css'
import './features/auth/auth.css'
import './features/today/today.css'
import './features/issues/issues.css'
import './features/kb/kb.css'
import './features/settings/settings.css'
import './features/activity/activity.css'
import './features/audit/audit.css'
import './editor/editor.css'
import './features/edit/edit.css'
import './features/history/history.css'
import './features/links/links.css'
import './features/meta/meta.css'
import './features/issues/board.css'
import './ui/frame.css'
import './features/palette/palette.css'
import './features/search/search.css'
import './features/settings/themeEditor.css'

import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { App } from './App'
import { offerUpgrade, watchStartup } from './data/build'
import { onBuildChange } from './data/client'
import { onDataRestore } from './data/epoch'
import { kbFor } from './data/kb'
import { createQueryClient } from './data/queries'
import './ui/tokens.css'
import './ui/shell.css'
import './ui/controls.css'

const qc = createQueryClient()
onDataRestore((outgoing) => {
  // If storage is unavailable, the epoch on each durable row still fences replay.
  const reload = () => window.location.reload()
  void kbFor(qc).discardForRestore(outgoing).then(reload, reload)
})

if (import.meta.env.PROD) {
  const build = document.querySelector<HTMLMetaElement>('meta[name="nucleus-build"]')?.content
  if (build) {
    watchStartup()
    onBuildChange(build, offerUpgrade)
  }
  // Browser policy or a failed install must leave ordinary web use intact.
  void registerShell().catch(() => undefined)
}

async function registerShell() {
  await navigator.serviceWorker?.register('/sw.js')
}

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <App queryClient={qc} />
  </StrictMode>,
)
