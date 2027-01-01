import { IconButton } from '../../ui/Button'
import { useCommands } from '../../ui/commands/registry'
import { copyForAgent } from '../../ui/copyForAgent'
import { CopyIcon } from '../../ui/icons'

/** Copies the open issue or page for an agent, and offers the same in the palette. Nothing without a `line`: the server doesn't have the item yet. */
export function CopyForAgent({ line, className }: {
  /** What it copies (ui/agentLine.ts). */
  line: string | undefined
  /** Its place. */
  className?: string
}) {
  const copy = () => void (line && copyForAgent(line))
  useCommands({ 'item.copy': !!line && copy })
  if (!line) return null
  return (
    <IconButton size="small" className={className} aria-label="Copy for agent" data-testid="copy-for-agent" onClick={copy}>
      <CopyIcon size={16} />
    </IconButton>
  )
}
