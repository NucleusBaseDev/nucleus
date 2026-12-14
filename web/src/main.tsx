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
