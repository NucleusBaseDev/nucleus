import { useRef, type ReactNode } from 'react'
import { useCan } from '../../data/access'
import { useKbContext } from '../../data/kbContext'
import { useHeadingFocus } from '../../ui/focus'

/** /o/<orgId>/w/<wsId>: a workspace's home. Its knowledge base's landing, or why there is none. */
export function WorkspaceHome({ landing }: { landing: ReactNode }) {
  const { orgId, ws } = useKbContext()
  const canRead = useCan(orgId, { workspaceId: ws.id, kbId: ws.kbId }, 'read_only')
  if (ws.kbEnabled && canRead) return landing
  return <WorkspaceEmpty />
}

function WorkspaceEmpty() {
  const { ws } = useKbContext()
  const ref = useRef<HTMLHeadingElement>(null)
  useHeadingFocus(ref)
  return (
    <section className="empty-state" data-testid="workspace-home">
      <h1 className="empty-state-title" ref={ref} tabIndex={-1}>
        {ws.name}
      </h1>
      <p className="empty-state-text">
        {ws.kbEnabled ? 'Its projects are in the rail.' : `Knowledge is off for ${ws.name}. Its projects are in the rail; an admin turns Knowledge on in the workspace’s settings.`}
      </p>
    </section>
  )
}
