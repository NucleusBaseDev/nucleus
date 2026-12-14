import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { App } from './App'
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

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <App queryClient={qc} />
  </StrictMode>,
)
